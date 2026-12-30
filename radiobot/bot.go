package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed mensagens.txt
var defaultTips string

// Sender é o que o bot precisa da conexão IRC (permite testar sem socket).
type Sender interface {
	Privmsg(target, text string)
	Notice(target, text string)
}

// Gêneros = mountpoints da rádio (config.AllGenres no site).
var genres = []struct{ Key, Label string }{
	{"geral", "Geral"}, {"gaucha", "Gaúcha"}, {"modao", "Modão"}, {"arrocha", "Arrocha"}, {"romantico", "Romântico"},
}

type Bot struct {
	cfg   Config
	radio Radio
	log   *slog.Logger
	now   func() time.Time

	roster   *Roster  // quem tem op no canal (alimentado pela sessão IRC)
	baseTips []string // do arquivo/embutidas; imutável após NewBot

	mu           sync.Mutex
	set          Settings // ajustável por !config (admin.go)
	sender       Sender
	nick         string
	lastSongID   string    // chave da última música vista
	lastAnnounce time.Time // último anúncio enviado
	songsSince   int       // trocas de música desde o último anúncio
	lastHuman    time.Time // última mensagem de gente no canal
	lastTip      time.Time // último aviso enviado
	lastTipCheck time.Time // última vez que um aviso "venceu" (enviado ou não)
	tipOrder     []int
	tipPos       int
	cooldown     map[string]time.Time // nick → último pedido aceito
	lastCmd      map[string]time.Time // nick → último comando (anti-flood)
	globalReqs   []time.Time          // pedidos enviados ao site no último minuto
	npFailing    bool
	requesters   map[int64]requester // id da música → quem pediu pelo chat
}

// requester: para o site, um pedido do chat é de um visitante anônimo (o bot),
// então o bot lembra (em memória) dos que passaram por ele.
type requester struct {
	name string
	at   time.Time
}

// requesterTTL evita creditar um pedido antigo quando o AutoDJ toca a mesma
// música muito depois (ex.: o pedido foi removido da fila pelo admin).
const requesterTTL = 6 * time.Hour

func NewBot(cfg Config, radio Radio) (*Bot, error) {
	b := &Bot{
		cfg: cfg, radio: radio, log: slog.Default(), now: time.Now, nick: cfg.Nick,
		roster:   NewRoster(),
		cooldown: map[string]time.Time{}, lastCmd: map[string]time.Time{},
		requesters: map[int64]requester{},
	}
	src := defaultTips
	if cfg.TipsFile != "" {
		data, err := os.ReadFile(cfg.TipsFile)
		if err != nil {
			return nil, fmt.Errorf("lendo RADIOBOT_TIPS_FILE: %w", err)
		}
		src = string(data)
	}
	b.baseTips = parseTips(src)

	def := defaultSettings(cfg)
	def.normalize()
	set, loaded, err := loadSettings(cfg.StateFile, def)
	if err != nil {
		// Arquivo corrompido não pode derrubar o bot: segue com o padrão
		// (e o próximo !config regrava o arquivo).
		b.log.Error("estado salvo ilegível; usando o padrão do ambiente", "error", err)
	} else if loaded {
		b.log.Info("configuração carregada do estado salvo (!config)", "file", cfg.StateFile)
	}
	b.set = set
	b.lastTipCheck = b.now()
	return b, nil
}

// parseTips: uma mensagem por linha; linhas vazias e começadas com # são
// ignoradas.
func parseTips(src string) []string {
	var out []string
	for _, l := range strings.Split(src, "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

func (b *Bot) SetSender(s Sender) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sender = s
}

// Roster expõe a lista de membros para a sessão IRC atualizar.
func (b *Bot) Roster() *Roster { return b.roster }

func (b *Bot) SetNick(n string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nick = n
}

func (b *Bot) notice(target, text string) {
	b.mu.Lock()
	s := b.sender
	b.mu.Unlock()
	if s != nil {
		s.Notice(target, text)
	}
}

func (b *Bot) say(target, text string) {
	b.mu.Lock()
	s := b.sender
	b.mu.Unlock()
	if s != nil {
		s.Privmsg(target, text)
	}
}

// ── Mensagens recebidas ──────────────────────────────────────────────────

// Matterbridge repassa o Telegram como "[Telegram] <nick> texto" (ver
// RemoteNickFormat em ansible/etc/matterbridge/matterbridge.toml.j2).
var reBridged = regexp.MustCompile(`^(?:\[[^\]]+\]\s*)?<([^>]+)>\s?(.*)$`)

// HandleMessage recebe todo PRIVMSG (canal ou privado) que não é do bot.
func (b *Bot) HandleMessage(from, target, text string) {
	if strings.HasPrefix(text, "\x01") { // CTCP
		if strings.HasPrefix(text, "\x01VERSION") {
			b.mu.Lock()
			s := b.sender
			b.mu.Unlock()
			if s != nil {
				s.Notice(from, "\x01VERSION SomDoMato RadioBot 1.0 — https://somdomato.com\x01")
			}
		}
		return
	}

	inChannel := strings.HasPrefix(target, "#")
	user := from
	for _, bn := range b.cfg.BridgeNicks {
		if strings.EqualFold(from, bn) {
			m := reBridged.FindStringSubmatch(text)
			if m == nil {
				return // mensagem de sistema da ponte
			}
			user, text = strings.TrimSpace(m[1]), m[2]
			break
		}
	}

	if inChannel {
		b.mu.Lock()
		b.lastHuman = b.now()
		b.mu.Unlock()
	}

	cmd, args, ok := parseCommand(text)
	if !ok {
		return
	}

	// Resposta: no canal, prefixada com o nick (também chega ao Telegram
	// pela ponte); em privado, direto para quem pediu.
	replyTo := target
	prefix := user + ": "
	if !inChannel {
		replyTo, prefix = from, ""
	}

	key := strings.ToLower(user)
	if from != user {
		key = "bridge:" + key
	}
	b.mu.Lock()
	if t, seen := b.lastCmd[key]; seen && b.now().Sub(t) < 3*time.Second {
		b.mu.Unlock()
		return // anti-flood silencioso
	}
	// O nick é livre: sem limpeza, trocar de nick encheria a memória.
	if len(b.lastCmd) >= 500 {
		for k, t := range b.lastCmd {
			if b.now().Sub(t) >= 3*time.Second {
				delete(b.lastCmd, k)
			}
		}
	}
	b.lastCmd[key] = b.now()
	b.mu.Unlock()

	reply := func(format string, a ...any) { b.say(replyTo, prefix+fmt.Sprintf(format, a...)) }

	if isAdminCommand(cmd) {
		// Pela ponte não há como provar quem é quem: "<Zé>" é só texto.
		if from != user {
			reply("Comandos de configuração só valem direto do IRC, para operadores do canal.")
			return
		}
		notice := func(format string, a ...any) { b.notice(from, fmt.Sprintf(format, a...)) }
		if !b.roster.IsOp(from) {
			notice("⛔ Só operadores (@) e donos (~) do %s podem configurar o bot.", b.cfg.Channel)
			return
		}
		go b.handleAdmin(from, args, notice)
		return
	}

	// Comandos que chamam a API rodam fora da goroutine de leitura do IRC
	// para nunca travar PING/PONG.
	go b.runCommand(cmd, args, user, key, reply)
}

func parseCommand(text string) (cmd, args string, ok bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "!") || len(text) < 2 {
		return "", "", false
	}
	cmd, args, _ = strings.Cut(text[1:], " ")
	return strings.ToLower(cmd), strings.TrimSpace(args), true
}

func (b *Bot) runCommand(cmd, args, user, userKey string, reply func(string, ...any)) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	switch cmd {
	case "ajuda", "help", "comandos", "socorro":
		reply("Comandos: !tocando [gênero] · !proxima · !buscar <música/artista> · !pedir <nº ou nome> · !ouvir [gênero] · !generos · !site (ops: !config ajuda)")

	case "tocando", "np", "agora", "musica", "música":
		genre, ok := normalizeGenre(args)
		if !ok {
			reply("Gênero desconhecido. Use: %s", genreList())
			return
		}
		np, err := b.radio.NowPlaying(ctx, genre)
		if err != nil || np.Now.Title == "" {
			b.log.Warn("now-playing", "error", err)
			reply("Não consegui ver o que está tocando agora 😕 Tente de novo em instantes.")
			return
		}
		label, by := "", ""
		if genre != "" && genre != "geral" {
			label = " (" + genreLabel(genre) + ")"
		} else { // pedidos só entram na fila do "geral"
			by = b.requestedBy(np)
		}
		reply("🎶 Tocando agora%s: %s%s%s", label, np.Now, by, b.songLink(np.Now))

	case "proxima", "próxima", "next", "fila":
		np, err := b.radio.NowPlaying(ctx, "")
		if err != nil {
			reply("Não consegui consultar a fila agora 😕")
			return
		}
		if np.Next == nil {
			reply("A fila está vazia — que tal pedir uma? !buscar <nome> e depois !pedir <nº>")
			return
		}
		reply("⏩ Próxima: %s", *np.Next)

	case "buscar", "busca", "procurar", "search":
		if len([]rune(args)) < 2 {
			reply("Use: !buscar <nome da música ou artista>")
			return
		}
		songs, err := b.radio.Search(ctx, args)
		if err != nil {
			b.log.Warn("busca", "error", err)
			reply("A busca falhou agora 😕 Tente de novo em instantes.")
			return
		}
		b.replySearch(reply, args, songs)

	case "pedir", "pedido", "request", "peço", "peco":
		b.handleRequest(ctx, args, user, userKey, reply)

	case "ouvir", "radio", "rádio", "stream", "link":
		genre, ok := normalizeGenre(args)
		if !ok {
			reply("Gênero desconhecido. Use: %s", genreList())
			return
		}
		if genre == "" {
			genre = "geral"
		}
		reply("🎧 Ouça no site: %s · ou direto no player: %s/%s.mp3", b.cfg.APIURL, b.cfg.StreamURL, genre)

	case "generos", "gêneros", "genero", "gênero":
		reply("Rádios: %s — ex.: !tocando modao, !ouvir gaucha", genreList())

	case "site":
		reply("🌐 %s · pedidos: %s/pedidos · chat: https://chat.somdomato.com", b.cfg.APIURL, b.cfg.APIURL)
	}
}

func (b *Bot) replySearch(reply func(string, ...any), query string, songs []Song) {
	if len(songs) == 0 {
		reply("Não achei \"%s\" na rádio 😕 Dá para pedir o download em %s/enviar", query, b.cfg.APIURL)
		return
	}
	const max = 5
	shown := songs
	if len(shown) > max {
		shown = shown[:max]
	}
	parts := make([]string, len(shown))
	for i, s := range shown {
		parts[i] = fmt.Sprintf("[%d] %s", s.ID, s)
	}
	extra := ""
	if len(songs) > max {
		extra = fmt.Sprintf(" (+%d, refine a busca)", len(songs)-max)
	}
	reply("🔎 %s%s — para pedir: !pedir <nº>", strings.Join(parts, " · "), extra)
}

func (b *Bot) handleRequest(ctx context.Context, args, user, userKey string, reply func(string, ...any)) {
	args = strings.TrimPrefix(strings.TrimSpace(args), "#")
	if args == "" {
		reply("Use: !pedir <nº> (veja o nº com !buscar) ou !pedir <nome da música>")
		return
	}
	b.mu.Lock()
	enabled := b.set.Requests
	b.mu.Unlock()
	if !enabled {
		reply("Os pedidos pelo chat estão pausados agora ⛔ — dá para pedir pelo site: %s/pedidos", b.cfg.APIURL)
		return
	}

	// Sem nº: busca e só pede direto se houver exatamente um resultado.
	id, err := strconv.ParseInt(args, 10, 64)
	var song *Song
	if err != nil || id <= 0 {
		songs, err := b.radio.Search(ctx, args)
		if err != nil {
			reply("A busca falhou agora 😕 Tente de novo em instantes.")
			return
		}
		song = pickSong(args, songs)
		if song == nil {
			b.replySearch(reply, args, songs)
			return
		}
		id = song.ID
	}

	b.mu.Lock()
	now := b.now()
	cd := b.set.RequestCooldown.D()
	if last, ok := b.cooldown[userKey]; ok && now.Sub(last) < cd {
		wait := cd - now.Sub(last)
		b.mu.Unlock()
		reply("Calma, peão! 🤠 Você pode fazer outro pedido em %s.", humanDuration(wait))
		return
	}
	// Teto global abaixo do limite do site (10/min por IP), deixando folga
	// para não esgotar a cota de quem pede pelo próprio site no mesmo IP.
	recent := b.globalReqs[:0]
	for _, t := range b.globalReqs {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	b.globalReqs = recent
	if len(recent) >= 8 {
		b.mu.Unlock()
		reply("Muitos pedidos agora! Tente de novo em um minutinho. ⏳")
		return
	}
	b.globalReqs = append(b.globalReqs, now)
	b.mu.Unlock()

	var res RequestResult
	if b.cfg.DryRun {
		res = RequestResult{OK: true, Message: "Pedido adicionado à fila! (simulação — RADIOBOT_DRY_RUN)"}
	} else {
		res, err = b.radio.Request(ctx, id)
	}
	switch {
	case errors.Is(err, ErrRateLimited):
		reply("O site está recebendo muitos pedidos agora. Tente de novo em um minutinho. ⏳")
		return
	case err != nil:
		b.log.Error("pedido", "song_id", id, "error", err)
		reply("Não deu para fazer o pedido agora 😕 Tente de novo em instantes.")
		return
	}

	if !res.OK {
		msg := res.Message
		if msg == "" {
			msg = "Pedido não aceito."
		}
		reply("❌ %s", msg)
		return
	}
	b.mu.Lock()
	b.cooldown[userKey] = b.now()
	b.rememberRequesterLocked(id, user)
	b.mu.Unlock()
	what := fmt.Sprintf("nº %d", id)
	if song != nil {
		what = song.String()
	}
	b.log.Info("pedido aceito", "user", userKey, "song_id", id)
	reply("✅ Pedido anotado: %s — já está na fila! 🎶", what)
}

// pickSong escolhe a música de um "!pedir <nome>": o resultado único da busca
// ou, se houver vários, o único cujo título (ou "título artista") é igual ao
// texto digitado, ignorando caixa e acentos — "!pedir ignora" com "Ignora" e
// "Ignora (Ao Vivo)" no acervo pede a primeira. Devolve nil se ambíguo.
func pickSong(query string, songs []Song) *Song {
	if len(songs) == 1 {
		return &songs[0]
	}
	norm := func(s string) string {
		s = foldAccents(s)
		s = strings.NewReplacer("—", " ", "-", " ", "&", " e ").Replace(s)
		return strings.Join(strings.Fields(s), " ")
	}
	q := norm(query)
	var match *Song
	for i := range songs {
		s := &songs[i]
		if norm(s.Title) == q || norm(s.Title+" "+s.Artist) == q {
			if match != nil {
				return nil // mais de um título idêntico: deixa o usuário escolher pelo nº
			}
			match = s
		}
	}
	return match
}

// rememberRequesterLocked anota quem pediu a música. Exige b.mu.
func (b *Bot) rememberRequesterLocked(id int64, user string) {
	now := b.now()
	for k, r := range b.requesters {
		if now.Sub(r.at) >= requesterTTL {
			delete(b.requesters, k)
		}
	}
	b.requesters[id] = requester{name: user, at: now}
}

// requestedBy devolve " · 🙋 pedida por <nick>", "por um ouvinte" se não se
// sabe quem foi (visitante sem conta no site, pedido de antes de o bot
// reiniciar) ou "" se não foi pedido.
func (b *Bot) requestedBy(np NowPlaying) string {
	if np.RequestedBy != "" { // pediu logado no site
		return " · 🙋 pedida por " + np.RequestedBy
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	r, ok := b.requesters[np.Now.ID]
	if !ok || b.now().Sub(r.at) >= requesterTTL {
		if np.Requested {
			return " · 🙋 pedida por um ouvinte"
		}
		return ""
	}
	return " · 🙋 pedida por " + r.name
}

func (b *Bot) songLink(s Song) string {
	if s.SongURL == "" {
		return ""
	}
	return " · " + b.cfg.APIURL + s.SongURL
}

// ── Tarefas periódicas ───────────────────────────────────────────────────

// RunAnnouncer consulta /api/now-playing (stream "geral") e anuncia no
// canal sempre que a música muda. A primeira leitura após iniciar só
// memoriza a faixa, para não repetir anúncio a cada restart/reconexão.
//
// Pedidos não seguem "!config anuncios" (intervalo, N músicas ou off): saem
// sempre, e não contam para o próximo anúncio normal. Só o "!config silencio"
// os cala.
func (b *Bot) RunAnnouncer(ctx context.Context) {
	t := time.NewTicker(b.cfg.PollInterval)
	defer t.Stop()
	for {
		b.checkNowPlaying(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (b *Bot) checkNowPlaying(ctx context.Context) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	np, err := b.radio.NowPlaying(cctx, "")
	if err != nil {
		b.mu.Lock()
		first := !b.npFailing
		b.npFailing = true
		b.mu.Unlock()
		if first { // loga só o início de cada sequência de falhas
			b.log.Warn("falha consultando now-playing", "error", err)
		}
		return
	}
	if np.Now.Title == "" {
		return
	}
	key := strconv.FormatInt(np.Now.ID, 10)
	if np.Now.ID == 0 {
		key = np.Now.Title + "\x00" + np.Now.Artist
	}

	by := b.requestedBy(np) // "" = não é pedido

	b.mu.Lock()
	if b.npFailing {
		b.log.Info("now-playing voltou a responder")
	}
	b.npFailing = false
	prev := b.lastSongID
	b.lastSongID = key
	now := b.now()
	changed := prev != "" && prev != key
	if changed {
		if b.set.Announce {
			b.songsSince++
		}
		// O pedido já tocou: a próxima vez que ela tocar não é dele.
		if id, err := strconv.ParseInt(prev, 10, 64); err == nil {
			delete(b.requesters, id)
		}
	}
	due := now.Sub(b.lastAnnounce) >= b.set.AnnounceGap.D()
	if n := b.set.AnnounceSongs; n > 0 { // "!config anuncios 5 músicas"
		due = b.songsSince >= n
	}
	audible := changed && !now.Before(b.set.MutedUntil) // !config silencio
	regular := audible && b.set.Announce && (b.lastAnnounce.IsZero() || due)
	send := regular || (audible && by != "")
	if regular {
		b.lastAnnounce = now
		b.songsSince = 0
	}
	b.mu.Unlock()

	if !send {
		return
	}
	b.say(b.cfg.Channel, fmt.Sprintf("🎶 Tocando agora: %s%s%s", np.Now, by, b.songLink(np.Now)))
}

// RunTips manda uma mensagem de ajuda/incentivo a cada intervalo de avisos,
// em ordem embaralhada sem repetir até passar por todas. Confere a cada 15s
// se o intervalo venceu, para que um "!config avisos 30m" valha na hora.
func (b *Bot) RunTips(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if tip, ok := b.tipDue(); ok {
				b.say(b.cfg.Channel, tip)
			}
		}
	}
}

// tipDue devolve um aviso se o intervalo venceu. O relógio do intervalo
// recomeça a cada vencimento mesmo quando nada sai (canal parado ou
// silêncio) — assim um aviso nunca é disparado logo depois de alguém falar.
func (b *Bot) tipDue() (string, bool) {
	b.mu.Lock()
	now := b.now()
	due := b.set.Tips && now.Sub(b.lastTipCheck) >= b.set.TipsInterval.D()
	if due {
		b.lastTipCheck = now
	}
	b.mu.Unlock()
	if !due {
		return "", false
	}
	return b.nextTip()
}

func (b *Bot) nextTip() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sender == nil || b.now().Before(b.set.MutedUntil) {
		return "", false
	}
	// Canal parado: não fala sozinho (evita "parede" de dicas sem ninguém).
	if b.set.TipsOnlyActive && !b.lastHuman.After(b.lastTip) {
		return "", false
	}
	return b.pickTipLocked()
}

// forceTip ("!config avisos agora") ignora silêncio e atividade do canal.
func (b *Bot) forceTip() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sender == nil {
		return "", false
	}
	return b.pickTipLocked()
}

func (b *Bot) pickTipLocked() (string, bool) {
	tips := b.tipsLocked()
	if len(tips) == 0 {
		return "", false
	}
	if b.tipPos >= len(b.tipOrder) || len(b.tipOrder) != len(tips) {
		b.tipOrder = rand.Perm(len(tips))
		b.tipPos = 0
	}
	tip := tips[b.tipOrder[b.tipPos]]
	b.tipPos++
	b.lastTip = b.now()
	return b.expand(tip), true
}

// tipsLocked: as mensagens em uso (personalizadas por !config ou as do
// arquivo). Exige b.mu.
func (b *Bot) tipsLocked() []string {
	if b.set.CustomTips != nil {
		return b.set.CustomTips
	}
	return b.baseTips
}

func (b *Bot) currentTips() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.tipsLocked()...)
}

// resetTipOrderLocked recomeça o embaralhamento (a lista mudou). Exige b.mu.
func (b *Bot) resetTipOrderLocked() {
	b.tipOrder, b.tipPos = nil, 0
}

func (b *Bot) expand(s string) string {
	return strings.NewReplacer(
		"{site}", b.cfg.APIURL,
		"{stream}", b.cfg.StreamURL+"/geral.mp3",
		"{canal}", b.cfg.Channel,
		"{nick}", b.nick,
	).Replace(s)
}

// ── Utilitários ──────────────────────────────────────────────────────────

func foldAccents(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä':
			return 'a'
		case 'é', 'ê', 'è':
			return 'e'
		case 'í', 'î':
			return 'i'
		case 'ó', 'ô', 'õ', 'ö':
			return 'o'
		case 'ú', 'ü', 'û':
			return 'u'
		case 'ç':
			return 'c'
		}
		return r
	}, strings.ToLower(s))
}

// normalizeGenre aceita "", "modão", "Gaucha"… e devolve a chave da API;
// "" significa o padrão (geral).
func normalizeGenre(s string) (string, bool) {
	s = foldAccents(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	for _, g := range genres {
		if s == g.Key {
			return g.Key, true
		}
	}
	return "", false
}

func genreLabel(key string) string {
	for _, g := range genres {
		if g.Key == key {
			return g.Label
		}
	}
	return key
}

func genreList() string {
	names := make([]string, len(genres))
	for i, g := range genres {
		names[i] = g.Key
	}
	return strings.Join(names, ", ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func humanDuration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d > day { // "2 dias", "1 mês e 3 dias", "1 dia e 6h"
		var parts []string
		if mo := d / month; mo > 0 {
			parts = append(parts, plural(int(mo), "mês", "meses"))
			d -= mo * month
		}
		if dd := d / day; dd > 0 {
			parts = append(parts, plural(int(dd), "dia", "dias"))
			d -= dd * day
		}
		if h := d / time.Hour; h > 0 {
			parts = append(parts, fmt.Sprintf("%dh", h))
		}
		return strings.Join(parts, " e ")
	}
	if d >= time.Hour {
		h, m := int(d.Hours()), int(d.Minutes())%60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%02d", h, m)
	}
	m, s := int(d.Minutes()), int(d.Seconds())%60
	if s == 0 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d min %ds", m, s)
}
