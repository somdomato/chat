package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ── Roster ───────────────────────────────────────────────────────────────

func TestRosterOpTracking(t *testing.T) {
	r := NewRoster()
	r.SetPrefix("(qaohv)~&@%+")
	r.SetChanModes("Ibe,k,fl,CEMRUimnstu")
	r.Names("~dono @Op %meio +voz comum Locutor")
	r.EndNames()

	for nick, want := range map[string]bool{"dono": true, "op": true, "OP": true, "meio": false, "voz": false, "comum": false, "estranho": false} {
		if got := r.IsOp(nick); got != want {
			t.Errorf("IsOp(%q) = %v, want %v", nick, got, want)
		}
	}

	// Parâmetros de outros modos (k, l, b) não podem desalinhar os nicks.
	r.Mode([]string{"+kol-v", "senha", "comum", "10", "voz"})
	if !r.IsOp("comum") {
		t.Error("+o com outros modos na mesma linha não foi aplicado")
	}
	r.Mode([]string{"-o+b", "Op", "*!*@spam"})
	if r.IsOp("op") {
		t.Error("-o não foi aplicado")
	}

	// multi-prefix: owner que perde ~ mas tem @ continua op.
	r.Names("~@chefe")
	r.EndNames()
	r.Mode([]string{"-q", "chefe"})
	if !r.IsOp("chefe") {
		t.Error("perdeu ~ mas ainda tem @")
	}
	if r.IsOp("dono") {
		t.Error("NAMES novo deveria substituir a lista antiga")
	}

	r.Rename("chefe", "Chefona")
	if !r.IsOp("chefona") || r.IsOp("chefe") {
		t.Error("NICK deveria levar os modos junto")
	}
	r.Part("chefona")
	if r.IsOp("chefona") {
		t.Error("quem saiu não é mais op")
	}
	r.Join("novato")
	if r.IsOp("novato") {
		t.Error("quem entra chega sem modo")
	}
}

// ── Sessão IRC: CAP e alimentação do roster ──────────────────────────────

func TestSessionCapAndRoster(t *testing.T) {
	b, _ := newTestBot(t, &fakeRadio{})
	c := &Conn{out: make(chan string, 64), done: make(chan struct{}), log: slog.Default()}
	s := &session{cfg: b.cfg, bot: b, conn: c, log: slog.Default(), nick: "Locutor", capWaiting: 2}
	sent := func() []string {
		var out []string
		for {
			select {
			case l := <-c.out:
				out = append(out, l)
			default:
				return out
			}
		}
	}
	feed := func(lines ...string) {
		for _, l := range lines {
			m, err := parseMessage(l)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.handle(m); err != nil {
				t.Fatal(err)
			}
		}
	}

	feed(":srv CAP * ACK :multi-prefix")
	if got := sent(); len(got) != 0 {
		t.Fatalf("CAP END cedo demais (SASL pendente): %v", got)
	}
	feed(":srv CAP * ACK :sasl")
	feed("AUTHENTICATE +")
	if got := sent(); len(got) != 2 || got[0] != "AUTHENTICATE PLAIN" {
		t.Fatalf("SASL: %v", got)
	}
	feed(":srv 903 Locutor :SASL ok")
	if got := sent(); len(got) != 1 || got[0] != "CAP END" {
		t.Fatalf("esperava CAP END após SASL: %v", got)
	}

	feed(
		":srv 005 Locutor PREFIX=(qaohv)~&@%+ CHANMODES=Ibe,k,fl,CEMRUimnstu :are supported",
		":Locutor!b@h JOIN #somdomato",
		":srv 353 Locutor = #somdomato :Locutor ~dono comum",
		":srv 366 Locutor #somdomato :End",
		":ChanServ!s@h MODE #somdomato +o comum",
		":x!x@h JOIN #somdomato",
		":dono!d@h NICK dona",
	)
	if !b.roster.IsOp("dona") || !b.roster.IsOp("comum") || b.roster.IsOp("x") {
		t.Fatal("roster não acompanhou NAMES/MODE/NICK/JOIN")
	}
	feed(":comum!c@h PART #somdomato :tchau", ":dona!d@h QUIT :fui")
	if b.roster.IsOp("comum") || b.roster.IsOp("dona") {
		t.Fatal("roster não acompanhou PART/QUIT")
	}
}

// ── !config: permissão ───────────────────────────────────────────────────

func opBot(t *testing.T, r Radio) (*Bot, *fakeSender) {
	t.Helper()
	b, s := newTestBot(t, r)
	b.roster.Names("@ana ~zeca joao")
	b.roster.EndNames()
	return b, s
}

func TestConfigRequiresOp(t *testing.T) {
	b, s := opBot(t, &fakeRadio{})
	b.HandleMessage("joao", "#somdomato", "!config avisos off")
	msgs := s.waitMsg(t, 1)
	if !strings.HasPrefix(msgs[0], "joao ⛔") {
		t.Fatalf("não-op deveria receber recusa por notice: %v", msgs)
	}
	if !b.set.Tips {
		t.Fatal("não-op conseguiu mudar a config")
	}

	// Pela ponte do Telegram nunca vale, mesmo com o nick de um op.
	b.HandleMessage("Matuto", "#somdomato", "[Telegram] <ana> !config avisos off")
	msgs = s.waitMsg(t, 2)
	if !strings.Contains(msgs[1], "só valem direto do IRC") || !b.set.Tips {
		t.Fatalf("ponte não pode configurar: %v", msgs)
	}

	// Owner, em privado.
	b.HandleMessage("zeca", "Locutor", "!config avisos off")
	msgs = s.waitMsg(t, 3)
	if !strings.HasPrefix(msgs[2], "zeca 🔇") {
		t.Fatalf("owner deveria poder: %v", msgs)
	}
	b.mu.Lock()
	tips := b.set.Tips
	b.mu.Unlock()
	if tips {
		t.Fatal("avisos deveriam estar desligados")
	}
}

// ── !config: efeitos ─────────────────────────────────────────────────────

func runAdmin(t *testing.T, b *Bot, args string) []string {
	t.Helper()
	var out []string
	b.handleAdmin("ana", args, func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) })
	return out
}

func TestConfigAnnounceGapAndMute(t *testing.T) {
	r := &fakeRadio{np: NowPlaying{Now: Song{ID: 1, Title: "A"}}}
	b, s := opBot(t, r)
	clock := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	ctx := context.Background()
	song := func(id int64) {
		r.mu.Lock()
		r.np.Now = Song{ID: id, Title: "M" + string(rune('0'+id))}
		r.mu.Unlock()
		b.checkNowPlaying(ctx)
	}

	if out := runAdmin(t, b, "anuncios 10m"); !strings.Contains(out[0], "um a cada 10 min") {
		t.Fatalf("resposta: %v", out)
	}
	b.checkNowPlaying(ctx) // memoriza
	song(2)                // anuncia
	clock = clock.Add(4 * time.Minute)
	song(3) // dentro do intervalo: pula
	clock = clock.Add(7 * time.Minute)
	song(4) // 11 min depois: anuncia
	if len(s.msgs) != 2 || !strings.Contains(s.msgs[1], "M4") {
		t.Fatalf("intervalo mínimo: %v", s.msgs)
	}

	runAdmin(t, b, "silencio 1h")
	clock = clock.Add(20 * time.Minute)
	song(5)
	if len(s.msgs) != 2 {
		t.Fatalf("silêncio não segurou o anúncio: %v", s.msgs)
	}
	runAdmin(t, b, "silencio off")
	song(6)
	if len(s.msgs) != 3 {
		t.Fatalf("depois do silêncio deveria anunciar: %v", s.msgs)
	}

	runAdmin(t, b, "anuncios off")
	song(7)
	if len(s.msgs) != 3 {
		t.Fatalf("anúncios desligados: %v", s.msgs)
	}
}

func TestConfigAnnounceSongsAndLimits(t *testing.T) {
	r := &fakeRadio{np: NowPlaying{Now: Song{ID: 1, Title: "A"}}}
	b, s := opBot(t, r)
	ctx := context.Background()
	song := func(id int64) {
		r.mu.Lock()
		r.np.Now = Song{ID: id, Title: "M" + string(rune('0'+id))}
		r.mu.Unlock()
		b.checkNowPlaying(ctx)
	}

	if out := runAdmin(t, b, "anuncios 3 músicas"); !strings.Contains(out[0], "um a cada 3 músicas") {
		t.Fatalf("resposta: %v", out)
	}
	b.checkNowPlaying(ctx) // memoriza
	for id := int64(2); id <= 8; id++ {
		song(id) // anuncia 2, 5, 8
	}
	if len(s.msgs) != 3 || !strings.Contains(s.msgs[1], "M5") || !strings.Contains(s.msgs[2], "M8") {
		t.Fatalf("a cada 3 músicas: %v", s.msgs)
	}

	if out := runAdmin(t, b, "anuncios 720m"); !strings.Contains(out[0], "um a cada 12h") || b.set.AnnounceSongs != 0 {
		t.Fatalf("720m: %v %+v", out, b.set)
	}
	if out := runAdmin(t, b, "anuncios 6 meses"); !strings.Contains(out[0], "um a cada 6 meses") {
		t.Fatalf("6 meses: %v", out)
	}
	if out := runAdmin(t, b, "anuncios 7 meses"); !strings.Contains(out[0], "7 meses passa do limite") {
		t.Fatalf("7 meses: %v", out)
	}
	if out := runAdmin(t, b, "anuncios 0 músicas"); !strings.Contains(out[0], "Use:") {
		t.Fatalf("0 músicas: %v", out)
	}
	if out := runAdmin(t, b, "anuncios 1 mes e 3 dias"); !strings.Contains(out[0], "1 mês e 3 dias") {
		t.Fatalf("1 mês e 3 dias: %v", out)
	}
}

func TestConfigTipsIntervalAndList(t *testing.T) {
	b, _ := opBot(t, &fakeRadio{})
	clock := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	b.lastTipCheck = clock
	b.HandleMessage("joao", "#somdomato", "oi")

	if out := runAdmin(t, b, "avisos 1m"); !strings.Contains(out[0], "Use:") {
		t.Fatalf("1m está abaixo do mínimo: %v", out)
	}
	runAdmin(t, b, "avisos 30m")
	clock = clock.Add(20 * time.Minute)
	if _, ok := b.tipDue(); ok {
		t.Fatal("aviso antes de 30 min")
	}
	clock = clock.Add(11 * time.Minute)
	if _, ok := b.tipDue(); !ok {
		t.Fatal("aviso deveria sair após 30 min")
	}

	n := len(b.baseTips)
	if out := runAdmin(t, b, "avisos add Olá {canal}!"); !strings.Contains(out[0], "nº "+strconv.Itoa(n+1)) {
		t.Fatalf("add: %v", out)
	}
	if out := runAdmin(t, b, "avisos lista"); len(out) != n+1 || !strings.HasSuffix(out[n], "Olá {canal}!") {
		t.Fatalf("lista: %v", out)
	}
	runAdmin(t, b, "avisos del 1")
	if got := len(b.currentTips()); got != n {
		t.Fatalf("del: %d mensagens", got)
	}
	if len(b.baseTips) != n {
		t.Fatal("del não pode alterar as mensagens base")
	}
	runAdmin(t, b, "avisos padrao")
	if b.set.CustomTips != nil {
		t.Fatal("padrao deveria voltar para as mensagens do arquivo")
	}
}

func TestConfigRequestsOffAndCooldown(t *testing.T) {
	r := &fakeRadio{result: RequestResult{OK: true}}
	b, s := opBot(t, r)
	runAdmin(t, b, "pedidos off")
	b.HandleMessage("joao", "#somdomato", "!pedir 10")
	msgs := s.waitMsg(t, 1)
	if !strings.Contains(msgs[0], "pausados") || len(r.requests) != 0 {
		t.Fatalf("pedidos pausados: %v %v", msgs, r.requests)
	}
	if out := runAdmin(t, b, "pedidos 0"); !strings.Contains(out[0], "sem cooldown") {
		t.Fatalf("pedidos 0: %v", out)
	}
	b.lastCmd = map[string]time.Time{} // pula o anti-flood de 3s
	b.HandleMessage("joao", "#somdomato", "!pedir 10")
	s.waitMsg(t, 2)
	b.lastCmd = map[string]time.Time{}
	b.HandleMessage("joao", "#somdomato", "!pedir 11")
	msgs = s.waitMsg(t, 3)
	if len(r.requests) != 2 || !strings.Contains(msgs[2], "✅") {
		t.Fatalf("sem cooldown, dois pedidos seguidos valem: %v %v", msgs, r.requests)
	}
}

func TestConfigPersistsAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	cfg := Config{Nick: "Locutor", Channel: "#somdomato", Announce: true, TipsInterval: 20 * time.Minute, RequestCooldown: 3 * time.Minute, StateFile: path}
	b, err := NewBot(cfg, &fakeRadio{})
	if err != nil {
		t.Fatal(err)
	}
	runAdmin(t, b, "avisos 45m")
	runAdmin(t, b, "anuncios 15m")
	runAdmin(t, b, "avisos add Mensagem nova")

	b2, err := NewBot(cfg, &fakeRadio{}) // "restart"
	if err != nil {
		t.Fatal(err)
	}
	if b2.set.TipsInterval.D() != 45*time.Minute || b2.set.AnnounceGap.D() != 15*time.Minute {
		t.Fatalf("estado não persistiu: %+v", b2.set)
	}
	if tips := b2.currentTips(); tips[len(tips)-1] != "Mensagem nova" {
		t.Fatalf("mensagens personalizadas não persistiram: %v", tips)
	}

	runAdmin(t, b2, "reset")
	b3, _ := NewBot(cfg, &fakeRadio{})
	if b3.set.TipsInterval.D() != 20*time.Minute || b3.set.AnnounceGap != 0 || b3.set.CustomTips != nil {
		t.Fatalf("reset não voltou ao padrão: %+v", b3.set)
	}

	// Arquivo corrompido não derruba o bot.
	if err := os.WriteFile(path, []byte("{lixo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b4, err := NewBot(cfg, &fakeRadio{}); err != nil || b4.set.TipsInterval.D() != 20*time.Minute {
		t.Fatalf("estado corrompido: %v %+v", err, b4)
	}
}

func TestParseUserDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"30": 30 * time.Minute, "30m": 30 * time.Minute, "30min": 30 * time.Minute, "2h": 2 * time.Hour,
		"1h30": 90 * time.Minute, "1h30m": 90 * time.Minute, "90s": 90 * time.Second, "0": 0, "2 horas": 2 * time.Hour,
		"720m": 12 * time.Hour, "3d": 3 * day, "2 dias": 2 * day, "1 mês": month, "6 meses": 6 * month,
		"1 mes e 15 dias": month + 15*day, "1d12": 36 * time.Hour, "1,5h": 90 * time.Minute, "1m30": 90 * time.Second,
	} {
		if got, ok := parseUserDuration(in); !ok || got != want {
			t.Errorf("parseUserDuration(%q) = %v,%v; want %v", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "abc", "-5", "on", "5 músicas", "2x", "1s30", "h"} {
		if _, ok := parseUserDuration(bad); ok {
			t.Errorf("parseUserDuration(%q) deveria falhar", bad)
		}
	}
}
