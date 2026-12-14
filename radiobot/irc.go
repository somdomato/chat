package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Cliente IRC mínimo, só com a biblioteca padrão: o bot precisa de pouco
// (registrar, SASL PLAIN, JOIN, PRIVMSG/NOTICE, PING), e evitar dependência
// externa mantém o build idêntico no Containerfile e no `go build` da VPS.

// Message é uma linha IRC já decomposta (RFC 1459 + tags IRCv3).
type Message struct {
	Tags    map[string]string
	Prefix  string
	Command string
	Params  []string
}

// Nick extrai o nick do prefixo "nick!user@host".
func (m Message) Nick() string {
	if i := strings.IndexByte(m.Prefix, '!'); i >= 0 {
		return m.Prefix[:i]
	}
	return m.Prefix
}

// Param devolve o i-ésimo parâmetro ou "" se não existir.
func (m Message) Param(i int) string {
	if i < len(m.Params) {
		return m.Params[i]
	}
	return ""
}

// Trailing devolve o último parâmetro (normalmente o texto da mensagem).
func (m Message) Trailing() string {
	if len(m.Params) == 0 {
		return ""
	}
	return m.Params[len(m.Params)-1]
}

func parseMessage(line string) (Message, error) {
	var m Message
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "@") {
		sp := strings.IndexByte(line, ' ')
		if sp < 0 {
			return m, errors.New("linha só com tags")
		}
		m.Tags = map[string]string{}
		for _, t := range strings.Split(line[1:sp], ";") {
			k, v, _ := strings.Cut(t, "=")
			m.Tags[k] = v
		}
		line = strings.TrimLeft(line[sp+1:], " ")
	}
	if strings.HasPrefix(line, ":") {
		sp := strings.IndexByte(line, ' ')
		if sp < 0 {
			return m, errors.New("linha só com prefixo")
		}
		m.Prefix = line[1:sp]
		line = strings.TrimLeft(line[sp+1:], " ")
	}
	for line != "" {
		if strings.HasPrefix(line, ":") {
			m.Params = append(m.Params, line[1:])
			break
		}
		p, rest, _ := strings.Cut(line, " ")
		if m.Command == "" {
			m.Command = strings.ToUpper(p)
		} else {
			m.Params = append(m.Params, p)
		}
		line = strings.TrimLeft(rest, " ")
	}
	if m.Command == "" {
		return m, errors.New("linha sem comando")
	}
	return m, nil
}

// maxLineText limita o texto de cada PRIVMSG/NOTICE: o servidor corta a
// linha inteira em 512 bytes, incluindo o prefixo "nick!user@host" que ele
// mesmo acrescenta ao repassar — 400 deixa folga.
const maxLineText = 400

// truncateUTF8 corta s em no máximo n bytes sem partir um caractere.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	const ellipsis = "…"
	cut := n - len(ellipsis)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + ellipsis
}

// sanitize remove quebras de linha que permitiriam injetar comandos IRC
// (ex.: um título de música com "\r\nQUIT" vindo da API).
//
// Também remove o seletor de variação U+FE0F (o "️" de ⚙️, ⚠️, ❤️…): ele
// transforma um símbolo de 1 coluna em emoji de 2, mas clientes de terminal
// (WeeChat, irssi) contam 1 e o terminal desenha 2 — o cursor se desalinha e
// sobram letras da tela anterior no meio da linha ("on|onf|<tempã>").
// Sem ele, o símbolo é desenhado com a mesma largura que o cliente calcula.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', 0:
			return ' '
		case '️':
			return -1
		}
		return r
	}, s)
}

// Conn é uma conexão registrada (ou registrando) com o servidor. A escrita
// passa por uma fila com limite de taxa (rajada de 4, depois 1 linha a cada
// 800ms) para o bot nunca ser derrubado por flood, mesmo se o fakelag do
// Ergo for ligado no futuro.
type Conn struct {
	nc  net.Conn
	log *slog.Logger
	out chan string

	closeOnce sync.Once
	done      chan struct{}
}

func dialIRC(ctx context.Context, cfg Config) (*Conn, error) {
	d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 60 * time.Second}
	var nc net.Conn
	var err error
	if cfg.TLS {
		host, _, _ := net.SplitHostPort(cfg.Server)
		td := &tls.Dialer{NetDialer: d, Config: &tls.Config{
			ServerName:         host,
			InsecureSkipVerify: cfg.TLSInsecure, //nolint:gosec // opt-in explícito, só para dev
			MinVersion:         tls.VersionTLS12,
		}}
		nc, err = td.DialContext(ctx, "tcp", cfg.Server)
	} else {
		nc, err = d.DialContext(ctx, "tcp", cfg.Server)
	}
	if err != nil {
		return nil, err
	}
	return &Conn{nc: nc, log: slog.Default(), out: make(chan string, 64), done: make(chan struct{})}, nil
}

// Send enfileira uma linha bruta. Nunca bloqueia: se a fila encher (servidor
// travado), a linha é descartada com log — melhor perder uma resposta do
// que travar o bot inteiro.
func (c *Conn) Send(format string, args ...any) {
	line := sanitize(fmt.Sprintf(format, args...))
	select {
	case c.out <- line:
	case <-c.done:
	default:
		c.log.Warn("fila de saída cheia, linha descartada", "line", line)
	}
}

func (c *Conn) Privmsg(target, text string) {
	c.Send("PRIVMSG %s :%s", target, truncateUTF8(sanitize(text), maxLineText))
}

func (c *Conn) Notice(target, text string) {
	c.Send("NOTICE %s :%s", target, truncateUTF8(sanitize(text), maxLineText))
}

func (c *Conn) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.nc.Close()
	})
}

func (c *Conn) writeLoop() {
	const burst = 4
	const refill = 800 * time.Millisecond
	tokens := burst
	last := time.Now()
	for {
		select {
		case <-c.done:
			return
		case line := <-c.out:
			// Repõe fichas pelo tempo passado; se não houver, espera.
			elapsed := time.Since(last)
			tokens += int(elapsed / refill)
			if tokens > burst {
				tokens = burst
			}
			if tokens == 0 {
				wait := refill - elapsed%refill
				select {
				case <-time.After(wait):
				case <-c.done:
					return
				}
				tokens = 1
			}
			tokens--
			last = time.Now()

			_ = c.nc.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if _, err := c.nc.Write([]byte(line + "\r\n")); err != nil {
				c.log.Warn("erro escrevendo no socket", "error", err)
				c.Close()
				return
			}
		}
	}
}

// session executa uma conexão completa (registro → loop de mensagens) até o
// servidor cair, o contexto ser cancelado ou ocorrer erro de leitura.
type session struct {
	cfg  Config
	bot  *Bot
	conn *Conn
	log  *slog.Logger

	nick         string
	registered   bool
	authed       bool
	capWaiting   int  // CAP REQ ainda sem ACK/NAK
	saslActive   bool // troca AUTHENTICATE em andamento
	capDone      bool // CAP END já enviado
	needRegister bool // SASL falhou: conta ainda não existe → NickServ REGISTER
}

func runSession(ctx context.Context, cfg Config, bot *Bot) error {
	conn, err := dialIRC(ctx, cfg)
	if err != nil {
		return fmt.Errorf("conectando em %s: %w", cfg.Server, err)
	}
	defer conn.Close()
	defer bot.SetSender(nil)

	s := &session{cfg: cfg, bot: bot, conn: conn, log: slog.Default(), nick: cfg.Nick}
	go conn.writeLoop()

	// Cancelamento externo (SIGTERM): despede-se e fecha.
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.nc.SetWriteDeadline(time.Now().Add(2 * time.Second))
			_, _ = conn.nc.Write([]byte("QUIT :Até logo! 🎶\r\n"))
			conn.Close()
		case <-conn.done:
		}
	}()

	// Keepalive: se nada chegar por 4 minutos, a conexão é dada como morta;
	// um PING nosso a cada 90s garante tráfego mesmo em canal parado.
	go func() {
		t := time.NewTicker(90 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				conn.Send("PING :keepalive")
			case <-conn.done:
				return
			}
		}
	}()

	// multi-prefix: NAMES traz todos os prefixos de cada nick (~@fulano),
	// não só o mais alto — o Roster precisa disso para não "esquecer" que
	// um owner também é op quando alguém tira o ~ dele. Pedidos separados:
	// um NAK em um não derruba o outro.
	bot.Roster().Reset()
	s.capWaiting = 1
	conn.Send("CAP REQ :multi-prefix")
	if cfg.Password != "" {
		s.capWaiting++
		conn.Send("CAP REQ :sasl")
	}
	conn.Send("NICK %s", cfg.Nick)
	conn.Send("USER %s 0 * :Bot da Rádio Som do Mato", strings.ToLower(cfg.Nick))

	sc := bufio.NewScanner(conn.nc)
	sc.Buffer(make([]byte, 0, 16*1024), 16*1024)
	for {
		_ = conn.nc.SetReadDeadline(time.Now().Add(4 * time.Minute))
		if !sc.Scan() {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err := sc.Err(); err != nil {
				return fmt.Errorf("lendo do servidor: %w", err)
			}
			return errors.New("conexão encerrada pelo servidor")
		}
		m, err := parseMessage(sc.Text())
		if err != nil {
			continue
		}
		if err := s.handle(m); err != nil {
			return err
		}
	}
}

func (s *session) handle(m Message) error {
	c := s.conn
	switch m.Command {
	case "PING":
		c.Send("PONG :%s", m.Trailing())

	case "ERROR":
		return fmt.Errorf("servidor: %s", m.Trailing())

	// ── SASL PLAIN ────────────────────────────────────────────────────────
	case "CAP":
		sub := strings.ToUpper(m.Param(1))
		caps := strings.Fields(m.Trailing())
		switch sub {
		case "ACK":
			s.capWaiting--
			for _, cp := range caps {
				if cp == "sasl" {
					s.saslActive = true
					c.Send("AUTHENTICATE PLAIN")
				}
			}
			s.finishCap()
		case "NAK":
			s.capWaiting--
			for _, cp := range caps {
				if cp == "sasl" {
					s.log.Warn("servidor não suporta SASL; seguindo sem conta")
				}
			}
			s.finishCap()
		}
	case "AUTHENTICATE":
		if m.Param(0) == "+" {
			payload := s.cfg.Nick + "\x00" + s.cfg.Nick + "\x00" + s.cfg.Password
			c.Send("AUTHENTICATE %s", base64.StdEncoding.EncodeToString([]byte(payload)))
		}
	case "903": // RPL_SASLSUCCESS
		s.authed = true
		s.saslActive = false
		s.log.Info("autenticado via SASL", "account", s.cfg.Nick)
		s.finishCap()
	case "902", "904", "905", "906": // falhas de SASL
		// Conta ainda não existe (primeiro boot): conecta sem conta e
		// registra via NickServ depois do 001 — próximos boots usam SASL.
		s.log.Warn("SASL falhou; tentará registrar a conta no NickServ", "code", m.Command, "msg", m.Trailing())
		s.needRegister = true
		s.saslActive = false
		s.finishCap()

	// ── Registro ──────────────────────────────────────────────────────────
	case "433", "432": // nick em uso / inválido
		if !s.registered {
			s.nick += "_"
			c.Send("NICK %s", s.nick)
		}
	case "001":
		s.registered = true
		s.nick = m.Param(0)
		s.log.Info("conectado", "server", s.cfg.Server, "nick", s.nick)
		// +B marca o cliente como bot (IRCv3 bot-mode, suportado pelo Ergo):
		// clientes como Gamja/The Lounge mostram um selo de "bot".
		c.Send("MODE %s +B", s.nick)
		if s.needRegister && s.cfg.Password != "" {
			c.Send("PRIVMSG NickServ :REGISTER %s", s.cfg.Password)
		}
		c.Send("JOIN %s", s.cfg.Channel)

	case "005": // RPL_ISUPPORT: como o servidor representa modos de canal
		for _, p := range m.Params[1:] {
			if v, ok := strings.CutPrefix(p, "PREFIX="); ok {
				s.bot.Roster().SetPrefix(v)
			} else if v, ok := strings.CutPrefix(p, "CHANMODES="); ok {
				s.bot.Roster().SetChanModes(v)
			}
		}

	// ── Quem está no canal e com qual modo (para o !config) ───────────────
	case "353": // RPL_NAMREPLY: <eu> <=|*|@> <canal> :<nicks>
		if strings.EqualFold(m.Param(2), s.cfg.Channel) {
			s.bot.Roster().Names(m.Trailing())
		}
	case "366": // RPL_ENDOFNAMES
		if strings.EqualFold(m.Param(1), s.cfg.Channel) {
			s.bot.Roster().EndNames()
		}
	case "MODE":
		if strings.EqualFold(m.Param(0), s.cfg.Channel) {
			s.bot.Roster().Mode(m.Params[1:])
		}
	case "PART":
		if strings.EqualFold(m.Param(0), s.cfg.Channel) {
			if strings.EqualFold(m.Nick(), s.nick) {
				s.bot.Roster().Reset()
			} else {
				s.bot.Roster().Part(m.Nick())
			}
		}
	case "QUIT":
		s.bot.Roster().Part(m.Nick())

	case "NICK":
		s.bot.Roster().Rename(m.Nick(), m.Param(0))
		if strings.EqualFold(m.Nick(), s.nick) {
			s.nick = m.Param(0)
		}

	case "JOIN":
		if !strings.EqualFold(m.Param(0), s.cfg.Channel) {
			break
		}
		if strings.EqualFold(m.Nick(), s.nick) {
			s.log.Info("entrou no canal", "channel", s.cfg.Channel)
			s.bot.Roster().Reset() // o NAMES que vem a seguir refaz a lista
			s.bot.SetSender(c)
			s.bot.SetNick(s.nick)
		} else {
			s.bot.Roster().Join(m.Nick())
		}

	case "KICK":
		if !strings.EqualFold(m.Param(0), s.cfg.Channel) {
			break
		}
		if strings.EqualFold(m.Param(1), s.nick) {
			s.log.Warn("expulso do canal; voltando em 15s", "by", m.Nick(), "reason", m.Trailing())
			s.bot.SetSender(nil)
			s.bot.Roster().Reset()
			time.AfterFunc(15*time.Second, func() { c.Send("JOIN %s", s.cfg.Channel) })
		} else {
			s.bot.Roster().Part(m.Param(1))
		}

	case "471", "473", "474", "475": // canal cheio / +i / banido / +k
		s.log.Error("não foi possível entrar no canal", "code", m.Command, "msg", m.Trailing())

	case "NOTICE":
		if strings.EqualFold(m.Nick(), "NickServ") {
			s.log.Info("NickServ", "msg", m.Trailing())
		}

	case "PRIVMSG":
		if strings.EqualFold(m.Nick(), s.nick) {
			return nil
		}
		s.bot.HandleMessage(m.Nick(), m.Param(0), m.Trailing())
	}
	return nil
}

// finishCap encerra a negociação quando todos os CAP REQ foram respondidos
// e o SASL (se houver) terminou.
func (s *session) finishCap() {
	if !s.capDone && s.capWaiting <= 0 && !s.saslActive {
		s.capDone = true
		s.conn.Send("CAP END")
	}
}
