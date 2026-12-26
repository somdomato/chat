package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// ── IRC ──────────────────────────────────────────────────────────────────

func TestParseMessage(t *testing.T) {
	m, err := parseMessage("@time=2026-01-01T00:00:00Z :joao!u@h PRIVMSG #somdomato :!pedir 250\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if m.Command != "PRIVMSG" || m.Nick() != "joao" || m.Param(0) != "#somdomato" || m.Trailing() != "!pedir 250" {
		t.Fatalf("parse errado: %+v", m)
	}
	if m.Tags["time"] != "2026-01-01T00:00:00Z" {
		t.Fatalf("tags: %+v", m.Tags)
	}
	m, _ = parseMessage("PING :irc.somdomato.com")
	if m.Command != "PING" || m.Trailing() != "irc.somdomato.com" {
		t.Fatalf("ping: %+v", m)
	}
}

func TestSanitizeAndTruncate(t *testing.T) {
	if got := sanitize("a\r\nQUIT :x"); strings.ContainsAny(got, "\r\n") {
		t.Fatalf("sanitize deixou quebra de linha: %q", got)
	}
	// U+FE0F desalinha clientes de terminal (WeeChat): visto no !config ajuda.
	if got := sanitize("\u2699\uFE0F !config"); got != "\u2699 !config" {
		t.Fatalf("sanitize deixou o seletor de variação: %q", got)
	}
	s := strings.Repeat("ç", 300) // 600 bytes
	got := truncateUTF8(s, 401)
	if len(got) > 401 || !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, "çç") {
		t.Fatalf("truncate: len=%d %q", len(got), got[len(got)-6:])
	}
	for _, r := range strings.TrimSuffix(got, "…") {
		if r != 'ç' {
			t.Fatalf("caractere partido: %q", r)
		}
	}
}

// ── Parsing do site ──────────────────────────────────────────────────────

// Capturado de GET https://somdomato.com/pedidos/buscar?q=amor (dez/2026).
const searchFixture = `<li class="flex items-center gap-3 px-4 py-2" id="song-2"><span class="cover h-10 w-10 shrink-0 rounded-md ring-1 ring-white/5"><img src="/covers/artistas/alan-e-alex/cover.webp" alt="Acabou o Amor" decoding="async"></span><div class="min-w-0 flex-1"><p class="truncate text-sm font-medium">Acabou o Amor</p><p class="truncate text-xs text-neutral-400">Alan e Alex</p></div><form hx-post="/pedidos/solicitar" hx-target="closest li" hx-swap="outerHTML"><input type="hidden" name="song_id" value="2"> <input type="hidden" name="csrf_token" value=""> <button type="submit" class="rounded-full bg-brand-600 px-3 py-1 text-xs font-medium text-white hover:bg-brand-500">Pedir</button></form></li><li class="flex items-center gap-3 px-4 py-2" id="song-26"><span class="cover"><img src="/x.webp" alt="Surto De Amor"></span><div class="min-w-0 flex-1"><p class="truncate text-sm font-medium">Surto De Amor</p><p class="truncate text-xs text-neutral-400">Bruno &amp; Marrone</p></div></li>`

func TestParseSearchHTML(t *testing.T) {
	got := parseSearchHTML(searchFixture)
	if len(got) != 2 {
		t.Fatalf("esperava 2 músicas, veio %d: %+v", len(got), got)
	}
	if got[0].ID != 2 || got[0].Title != "Acabou o Amor" || got[0].Artist != "Alan e Alex" {
		t.Fatalf("música 0: %+v", got[0])
	}
	if got[1].ID != 26 || got[1].Artist != "Bruno & Marrone" {
		t.Fatalf("música 1 (entidade HTML): %+v", got[1])
	}
	none := `<li class="px-4 py-3 text-sm text-neutral-400">Nenhuma música encontrada para "xyz". <a href="/enviar?q=xyz">Buscar para baixar</a></li>`
	if r := parseSearchHTML(none); len(r) != 0 {
		t.Fatalf("sem resultados deveria ser vazio: %+v", r)
	}
}

func TestParseRequestHTML(t *testing.T) {
	ok := parseRequestHTML(`<li class="px-4 py-2 text-sm text-brand-300">Pedido adicionado à fila!</li>`)
	if !ok.OK || ok.Message != "Pedido adicionado à fila!" {
		t.Fatalf("sucesso: %+v", ok)
	}
	bad := parseRequestHTML(`<li class="px-4 py-2 text-sm text-red-400">Essa música tocou há pouco. Escolha outra!</li>`)
	if bad.OK || !strings.Contains(bad.Message, "tocou há pouco") {
		t.Fatalf("recusa: %+v", bad)
	}
}

func TestRadioClientRequest(t *testing.T) {
	var gotCookie, gotForm, gotID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pedidos/solicitar":
			c, _ := r.Cookie("sdm_csrf")
			if c != nil {
				gotCookie = c.Value
			}
			gotForm, gotID = r.FormValue("csrf_token"), r.FormValue("song_id")
			_, _ = w.Write([]byte(`<li class="px-4 py-2 text-sm text-brand-300">Pedido adicionado à fila!</li>`))
		case "/api/now-playing":
			_, _ = w.Write([]byte(`{"now":{"id":250,"title":"Hoje Sonhei Com Você","artist":"Humberto & Ronaldo","songUrl":"/artistas/humberto-e-ronaldo/250","requestedBy":"Zeca"},"next":{"id":0,"title":"Chorei na Camisa","artist":"Paraná"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := newRadioClient(srv.URL)
	res, err := c.Request(context.Background(), 250)
	if err != nil || !res.OK {
		t.Fatalf("pedido: %+v %v", res, err)
	}
	if gotCookie == "" || gotCookie != gotForm || gotID != "250" {
		t.Fatalf("CSRF double-submit: cookie=%q form=%q id=%q", gotCookie, gotForm, gotID)
	}

	np, err := c.NowPlaying(context.Background(), "")
	if err != nil || np.Now.ID != 250 || np.RequestedBy != "Zeca" || np.Now.Artist != "Humberto & Ronaldo" || np.Next == nil || np.Next.Title != "Chorei na Camisa" {
		t.Fatalf("now-playing: %+v %v", np, err)
	}
}

// Deploy do site: o nginx devolve 502 por ~1s enquanto a API reinicia. GET
// deve tentar de novo; POST (pedido) nunca, para não enfileirar em dobro.
func TestRadioClientRetriesGetOn502(t *testing.T) {
	var searches, requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pedidos/buscar":
			searches++
			if searches == 1 {
				http.Error(w, "bad gateway", http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(searchFixture))
		case "/pedidos/solicitar":
			requests++
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	c := newRadioClient(srv.URL)
	songs, err := c.Search(context.Background(), "amor")
	if err != nil || len(songs) == 0 || searches != 2 {
		t.Fatalf("busca: songs=%d err=%v tentativas=%d", len(songs), err, searches)
	}
	if _, err := c.Request(context.Background(), 1); err == nil || requests != 1 {
		t.Fatalf("pedido: err=%v tentativas=%d (POST não pode ser repetido)", err, requests)
	}
}

// ── Bot ──────────────────────────────────────────────────────────────────

type fakeRadio struct {
	mu       sync.Mutex
	np       NowPlaying
	songs    []Song
	requests []int64
	result   RequestResult
}

func (f *fakeRadio) NowPlaying(context.Context, string) (NowPlaying, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.np, nil
}
func (f *fakeRadio) Search(context.Context, string) ([]Song, error) { return f.songs, nil }
func (f *fakeRadio) Request(_ context.Context, id int64) (RequestResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, id)
	return f.result, nil
}

type fakeSender struct {
	mu   sync.Mutex
	msgs []string
}

func (f *fakeSender) Privmsg(target, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, target+" "+text)
}
func (f *fakeSender) Notice(target, text string) { f.Privmsg(target, text) }

// waitMsg espera a resposta (comandos rodam em goroutine).
func (f *fakeSender) waitMsg(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		if len(f.msgs) >= n {
			out := append([]string(nil), f.msgs...)
			f.mu.Unlock()
			return out
		}
		f.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("esperava %d mensagens, veio %v", n, f.msgs)
	return nil
}

func newTestBot(t *testing.T, r Radio) (*Bot, *fakeSender) {
	t.Helper()
	cfg := Config{
		Nick: "Locutor", Channel: "#somdomato", APIURL: "https://somdomato.com",
		StreamURL: "https://radio.somdomato.com", RequestCooldown: 3 * time.Minute, TipsInterval: 20 * time.Minute,
		BridgeNicks: []string{"Matuto"}, Announce: true, TipsOnlyIfAlive: true,
	}
	b, err := NewBot(cfg, r)
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSender{}
	b.SetSender(s)
	return b, s
}

func TestRequestByIDAndCooldown(t *testing.T) {
	r := &fakeRadio{result: RequestResult{OK: true, Message: "Pedido adicionado à fila!"}}
	b, s := newTestBot(t, r)
	clock := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }

	b.HandleMessage("joao", "#somdomato", "!pedir 250")
	msgs := s.waitMsg(t, 1)
	if !strings.Contains(msgs[0], "joao: ✅") || len(r.requests) != 1 || r.requests[0] != 250 {
		t.Fatalf("pedido por nº: %v %v", msgs, r.requests)
	}

	clock = clock.Add(10 * time.Second) // passa o anti-flood, não o cooldown
	b.HandleMessage("joao", "#somdomato", "!pedir 251")
	msgs = s.waitMsg(t, 2)
	if !strings.Contains(msgs[1], "Calma") || len(r.requests) != 1 {
		t.Fatalf("cooldown não aplicado: %v %v", msgs, r.requests)
	}
}

func TestRequestByNameAmbiguous(t *testing.T) {
	r := &fakeRadio{songs: []Song{{ID: 2, Title: "Acabou o Amor", Artist: "Alan e Alex"}, {ID: 26, Title: "Surto De Amor", Artist: "Bruno & Marrone"}}}
	b, s := newTestBot(t, r)
	b.HandleMessage("maria", "#somdomato", "!pedir amor")
	msgs := s.waitMsg(t, 1)
	if !strings.Contains(msgs[0], "[2] Acabou o Amor — Alan e Alex") || len(r.requests) != 0 {
		t.Fatalf("ambíguo deveria listar sem pedir: %v %v", msgs, r.requests)
	}
}

// Visto no chat: "!pedir ignora" listava [360] Ignora (Ao Vivo) e [106] Ignora
// para sempre, sem nunca pedir — o título exato deve ganhar.
func TestRequestByNameExactTitleWins(t *testing.T) {
	r := &fakeRadio{
		songs: []Song{
			{ID: 360, Title: "Ignora (Ao Vivo)", Artist: "Felipe e Rodrigo"},
			{ID: 106, Title: "Ignora", Artist: "Felipe & Rodrigo"},
		},
		result: RequestResult{OK: true},
	}
	b, s := newTestBot(t, r)
	b.HandleMessage("maria", "#somdomato", "!pedir ignora")
	msgs := s.waitMsg(t, 1)
	if !strings.Contains(msgs[0], "✅") || len(r.requests) != 1 || r.requests[0] != 106 {
		t.Fatalf("título exato deveria ser pedido: %v %v", msgs, r.requests)
	}
}

func TestPickSong(t *testing.T) {
	dup := []Song{{ID: 1, Title: "Ignora", Artist: "A"}, {ID: 2, Title: "Ignora", Artist: "B"}}
	if got := pickSong("ignora", dup); got != nil {
		t.Fatalf("dois títulos idênticos deveria ser ambíguo, veio %v", got)
	}
	if got := pickSong("ignora b", dup); got == nil || got.ID != 2 {
		t.Fatalf("título + artista deveria desambiguar, veio %v", got)
	}
	acc := []Song{{ID: 7, Title: "Evidências", Artist: "X"}, {ID: 8, Title: "Evidências (Ao Vivo)", Artist: "X"}}
	if got := pickSong("EVIDENCIAS", acc); got == nil || got.ID != 7 {
		t.Fatalf("deveria ignorar caixa/acentos, veio %v", got)
	}
}

func TestBridgedTelegramCommand(t *testing.T) {
	r := &fakeRadio{np: NowPlaying{Now: Song{ID: 7, Title: "Evidências", Artist: "Chitãozinho & Xororó", SongURL: "/artistas/x/7"}}}
	b, s := newTestBot(t, r)
	b.HandleMessage("Matuto", "#somdomato", "[Telegram] <Zé> !tocando")
	msgs := s.waitMsg(t, 1)
	want := "#somdomato Zé: 🎶 Tocando agora: Evidências — Chitãozinho & Xororó · https://somdomato.com/artistas/x/7"
	if msgs[0] != want {
		t.Fatalf("ponte:\n got %q\nwant %q", msgs[0], want)
	}
}

func TestAnnouncerOnlyOnChange(t *testing.T) {
	r := &fakeRadio{np: NowPlaying{Now: Song{ID: 1, Title: "A", Artist: "X"}}}
	b, s := newTestBot(t, r)
	ctx := context.Background()
	b.checkNowPlaying(ctx) // primeira leitura: só memoriza
	b.checkNowPlaying(ctx) // mesma música: nada
	r.mu.Lock()
	r.np.Now = Song{ID: 2, Title: "B", Artist: "Y"}
	r.mu.Unlock()
	b.checkNowPlaying(ctx)
	if len(s.msgs) != 1 || !strings.Contains(s.msgs[0], "Tocando agora: B — Y") {
		t.Fatalf("anúncios: %v", s.msgs)
	}
}

func TestAnnounceNamesRequester(t *testing.T) {
	r := &fakeRadio{np: NowPlaying{Now: Song{ID: 1, Title: "A", Artist: "X"}}, result: RequestResult{OK: true}}
	b, s := newTestBot(t, r)
	clock := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	play := func(id int64, title string) {
		r.mu.Lock()
		r.np.Now = Song{ID: id, Title: title, Artist: "Y"}
		r.mu.Unlock()
		b.checkNowPlaying(context.Background())
	}
	b.checkNowPlaying(context.Background())

	b.HandleMessage("Matuto", "#somdomato", "[Telegram] <Zé> !pedir 2")
	s.waitMsg(t, 1)
	play(2, "B")
	if got := s.waitMsg(t, 2)[1]; !strings.Contains(got, "B — Y · 🙋 pedida por Zé") {
		t.Fatalf("anúncio sem quem pediu: %q", got)
	}
	b.HandleMessage("joao", "#somdomato", "!tocando")
	if got := s.waitMsg(t, 3)[2]; !strings.Contains(got, "pedida por Zé") {
		t.Fatalf("!tocando sem quem pediu: %q", got)
	}
	b.HandleMessage("ana", "#somdomato", "!tocando modao")
	if got := s.waitMsg(t, 4)[3]; strings.Contains(got, "pedida por") {
		t.Fatalf("pedido só vale para o geral: %q", got)
	}

	// Sem pedido pelo chat, e a mesma música de novo depois: ninguém é citado.
	play(3, "C")
	play(2, "B")
	for _, got := range s.waitMsg(t, 6)[4:] {
		if strings.Contains(got, "pedida por") {
			t.Fatalf("crédito indevido: %q", got)
		}
	}

	// Pedido feito no site por quem estava logado.
	r.mu.Lock()
	r.np.RequestedBy = "Zeca"
	r.mu.Unlock()
	play(5, "E")
	if got := s.waitMsg(t, 7)[6]; !strings.Contains(got, "pedida por Zeca") {
		t.Fatalf("anúncio sem quem pediu no site: %q", got)
	}
	r.mu.Lock()
	r.np.RequestedBy = ""
	r.mu.Unlock()

	// Pedido que nunca tocou expira.
	b.HandleMessage("maria", "#somdomato", "!pedir 4")
	s.waitMsg(t, 8)
	clock = clock.Add(requesterTTL)
	play(4, "D")
	if got := s.waitMsg(t, 9)[8]; strings.Contains(got, "pedida por") {
		t.Fatalf("pedido expirado foi creditado: %q", got)
	}
}

// Pedidos saem sempre, seja qual for o "!config anuncios"; só o silêncio cala.
func TestRequestsIgnoreAnnounceRules(t *testing.T) {
	r := &fakeRadio{}
	b, s := newTestBot(t, r)
	clock := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	id := int64(0)
	play := func(requested bool, by string) (out string) {
		id++
		r.np = NowPlaying{Now: Song{ID: id, Title: "M", Artist: "Y"}, Requested: requested, RequestedBy: by}
		n := len(s.msgs)
		b.checkNowPlaying(context.Background())
		return strings.Join(s.msgs[n:], "|")
	}
	play(false, "")

	b.set.AnnounceSongs = 3
	b.lastAnnounce = clock
	play(false, "")                                                           // 1
	if got := play(true, "Zeca"); !strings.Contains(got, "pedida por Zeca") { // 2
		t.Fatalf("pedido deveria furar o N músicas: %q", got)
	}
	if got := play(false, ""); got == "" { // 3: o pedido não zerou a contagem
		t.Fatal("o pedido não deveria adiar o anúncio normal")
	}

	b.set.AnnounceSongs, b.set.AnnounceGap = 0, Duration(time.Hour)
	if got := play(true, ""); !strings.Contains(got, "pedida por um ouvinte") {
		t.Fatalf("pedido anônimo deveria furar o intervalo: %q", got)
	}
	if got := play(false, ""); got != "" {
		t.Fatalf("música normal deveria respeitar o intervalo: %q", got)
	}

	b.set.Announce = false
	if got := play(true, "Zeca"); !strings.Contains(got, "pedida por Zeca") {
		t.Fatalf("pedido deveria sair com anúncios off: %q", got)
	}
	if got := play(false, ""); got != "" {
		t.Fatalf("anúncios off: %q", got)
	}

	b.set.MutedUntil = clock.Add(time.Hour)
	if got := play(true, "Zeca"); got != "" {
		t.Fatalf("silêncio deveria calar pedidos: %q", got)
	}
}

func TestTipsOnlyWhenChannelActive(t *testing.T) {
	b, _ := newTestBot(t, &fakeRadio{})
	clock := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	if _, ok := b.nextTip(); ok {
		t.Fatal("canal sem conversa não deveria receber dica")
	}
	b.HandleMessage("joao", "#somdomato", "boa noite pessoal")
	clock = clock.Add(time.Minute)
	tip, ok := b.nextTip()
	if !ok || tip == "" || strings.Contains(tip, "{") {
		t.Fatalf("dica: %q ok=%v", tip, ok)
	}
	if _, ok := b.nextTip(); ok {
		t.Fatal("sem conversa nova desde a última dica, não deveria repetir")
	}
}

func TestNormalizeGenre(t *testing.T) {
	for in, want := range map[string]string{"": "", "Modão": "modao", "gaúcha": "gaucha", "ROMÂNTICO": "romantico"} {
		if got, ok := normalizeGenre(in); !ok || got != want {
			t.Errorf("normalizeGenre(%q) = %q,%v; want %q", in, got, ok, want)
		}
	}
	if _, ok := normalizeGenre("rock"); ok {
		t.Error("rock não é gênero da rádio")
	}
}
