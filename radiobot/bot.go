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

	mu         sync.Mutex
	sender     Sender
	nick       string
	lastSongID string    // chave da última música anunciada
	lastHuman  time.Time // última mensagem de gente no canal
	lastTip    time.Time
	tips       []string
	tipOrder   []int
	tipPos     int
	cooldown   map[string]time.Time // nick → último pedido aceito
	lastCmd    map[string]time.Time // nick → último comando (anti-flood)
	globalReqs []time.Time          // pedidos enviados ao site no último minuto
	npFailing  bool
}

func NewBot(cfg Config, radio Radio) (*Bot, error) {
	b := &Bot{
		cfg: cfg, radio: radio, log: slog.Default(), now: time.Now, nick: cfg.Nick,
		cooldown: map[string]time.Time{}, lastCmd: map[string]time.Time{},
	}
	src := defaultTips
	if cfg.TipsFile != "" {
		data, err := os.ReadFile(cfg.TipsFile)
		if err != nil {
			return nil, fmt.Errorf("lendo RADIOBOT_TIPS_FILE: %w", err)
		}
		src = string(data)
	}
	b.tips = parseTips(src)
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

func (b *Bot) SetNick(n string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nick = n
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
	b.lastCmd[key] = b.now()
	b.mu.Unlock()

	reply := func(format string, a ...any) { b.say(replyTo, prefix+fmt.Sprintf(format, a...)) }

	// Comandos que chamam a API rodam fora da goroutine de leitura do IRC
	// para nunca travar PING/PONG.
	go b.runCommand(cmd, args, key, reply)
}

func parseCommand(text string) (cmd, args string, ok bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "!") || len(text) < 2 {
		return "", "", false
	}
	cmd, args, _ = strings.Cut(text[1:], " ")
	return strings.ToLower(cmd), strings.TrimSpace(args), true
}

func (b *Bot) runCommand(cmd, args, userKey string, reply func(string, ...any)) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	switch cmd {
	case "ajuda", "help", "comandos", "socorro":
		reply("Comandos: !tocando [gênero] · !proxima · !buscar <música/artista> · !pedir <nº ou nome> · !ouvir [gênero] · !generos · !site")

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
		label := ""
		if genre != "" && genre != "geral" {
			label = " (" + genreLabel(genre) + ")"
		}
		reply("🎶 Tocando agora%s: %s%s", label, np.Now, b.songLink(np.Now))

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
		reply("⏭️ Próxima: %s", *np.Next)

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
		b.handleRequest(ctx, args, userKey, reply)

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

func (b *Bot) handleRequest(ctx context.Context, args, userKey string, reply func(string, ...any)) {
	args = strings.TrimPrefix(strings.TrimSpace(args), "#")
	if args == "" {
		reply("Use: !pedir <nº> (veja o nº com !buscar) ou !pedir <nome da música>")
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
		if len(songs) != 1 {
			b.replySearch(reply, args, songs)
			return
		}
		song = &songs[0]
		id = song.ID
	}

	b.mu.Lock()
	now := b.now()
	if last, ok := b.cooldown[userKey]; ok && now.Sub(last) < b.cfg.RequestCooldown {
		wait := b.cfg.RequestCooldown - now.Sub(last)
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
	b.mu.Unlock()
	what := fmt.Sprintf("nº %d", id)
	if song != nil {
		what = song.String()
	}
	b.log.Info("pedido aceito", "user", userKey, "song_id", id)
	reply("✅ Pedido anotado: %s — já está na fila! 🎶", what)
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
func (b *Bot) RunAnnouncer(ctx context.Context) {
	if !b.cfg.Announce {
		return
	}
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

	b.mu.Lock()
	if b.npFailing {
		b.log.Info("now-playing voltou a responder")
	}
	b.npFailing = false
	prev := b.lastSongID
	b.lastSongID = key
	b.mu.Unlock()

	if prev == "" || prev == key {
		return
	}
	b.say(b.cfg.Channel, fmt.Sprintf("🎶 Tocando agora: %s%s", np.Now, b.songLink(np.Now)))
}

// RunTips manda uma mensagem de ajuda/incentivo a cada TipsInterval, em
// ordem embaralhada sem repetir até passar por todas.
func (b *Bot) RunTips(ctx context.Context) {
	if b.cfg.TipsInterval <= 0 || len(b.tips) == 0 {
		return
	}
	t := time.NewTicker(b.cfg.TipsInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if tip, ok := b.nextTip(); ok {
				b.say(b.cfg.Channel, tip)
			}
		}
	}
}

func (b *Bot) nextTip() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sender == nil {
		return "", false
	}
	// Canal parado: não fala sozinho (evita "parede" de dicas sem ninguém).
	if b.cfg.TipsOnlyIfAlive && !b.lastHuman.After(b.lastTip) {
		return "", false
	}
	if b.tipPos >= len(b.tipOrder) {
		b.tipOrder = rand.Perm(len(b.tips))
		b.tipPos = 0
	}
	tip := b.tips[b.tipOrder[b.tipPos]]
	b.tipPos++
	b.lastTip = b.now()
	return b.expand(tip), true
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

func humanDuration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	m, s := int(d.Minutes()), int(d.Seconds())%60
	if s == 0 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d min %ds", m, s)
}
