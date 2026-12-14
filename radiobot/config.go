package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config vem inteiramente de variáveis de ambiente (RADIOBOT_*): em dev o
// compose.radiobot.yml as preenche a partir de podman/.env; em produção a
// unit systemd lê /etc/radiobot/radiobot.env (gerado pelo Ansible).
type Config struct {
	Server      string // host:porta do Ergo
	TLS         bool
	TLSInsecure bool // só para dev/teste com certificado autoassinado

	Nick     string
	Password string // senha da conta (SASL PLAIN); vazio = sem conta
	Channel  string

	APIURL    string // site/API da rádio (ex.: https://somdomato.com)
	StreamURL string // base do Icecast (ex.: https://radio.somdomato.com)

	PollInterval    time.Duration // intervalo de consulta de /api/now-playing
	Announce        bool          // anuncia cada música nova no canal
	TipsInterval    time.Duration // 0 desliga as mensagens periódicas
	TipsFile        string        // vazio = mensagens embutidas (mensagens.txt)
	TipsOnlyIfAlive bool          // só manda dica se alguém falou desde a última

	RequestCooldown time.Duration // intervalo mínimo entre pedidos do mesmo nick
	BridgeNicks     []string      // nicks de pontes (Matterbridge) cujas mensagens são "desembrulhadas"
	DryRun          bool          // simula pedidos sem chamar a API (dev local)
	StateFile       string        // onde salvar o que for mudado por !config; vazio = só em memória
}

func loadConfig() (Config, error) {
	c := Config{
		Server:      env("RADIOBOT_IRC_SERVER", "127.0.0.1:6667"),
		Nick:        env("RADIOBOT_NICK", "Locutor"),
		Password:    os.Getenv("RADIOBOT_PASSWORD"),
		Channel:     env("RADIOBOT_CHANNEL", "#somdomato"),
		APIURL:      strings.TrimRight(env("RADIOBOT_API_URL", "https://somdomato.com"), "/"),
		StreamURL:   strings.TrimRight(env("RADIOBOT_STREAM_URL", "https://radio.somdomato.com"), "/"),
		TipsFile:    os.Getenv("RADIOBOT_TIPS_FILE"),
		StateFile:   os.Getenv("RADIOBOT_STATE_FILE"),
		BridgeNicks: splitList(env("RADIOBOT_BRIDGE_NICKS", "Matuto")),
	}

	var err error
	parse := func(f func() error) {
		if err == nil {
			err = f()
		}
	}
	parse(func() (e error) { c.TLS, e = envBool("RADIOBOT_IRC_TLS", false); return })
	parse(func() (e error) { c.TLSInsecure, e = envBool("RADIOBOT_IRC_TLS_INSECURE", false); return })
	parse(func() (e error) { c.Announce, e = envBool("RADIOBOT_ANNOUNCE", true); return })
	parse(func() (e error) { c.TipsOnlyIfAlive, e = envBool("RADIOBOT_TIPS_ONLY_IF_ACTIVE", true); return })
	parse(func() (e error) { c.DryRun, e = envBool("RADIOBOT_DRY_RUN", false); return })
	parse(func() (e error) { c.PollInterval, e = envDuration("RADIOBOT_POLL_INTERVAL", 15*time.Second); return })
	parse(func() (e error) { c.TipsInterval, e = envDuration("RADIOBOT_TIPS_INTERVAL", 20*time.Minute); return })
	parse(func() (e error) {
		c.RequestCooldown, e = envDuration("RADIOBOT_REQUEST_COOLDOWN", 3*time.Minute)
		return
	})
	if err != nil {
		return c, err
	}

	if !strings.HasPrefix(c.Channel, "#") {
		return c, fmt.Errorf("RADIOBOT_CHANNEL deve começar com '#': %q", c.Channel)
	}
	if c.PollInterval < 5*time.Second {
		return c, fmt.Errorf("RADIOBOT_POLL_INTERVAL muito baixo (%s, mínimo 5s)", c.PollInterval)
	}
	if strings.ContainsAny(c.Nick, " ,*?!@#:") || c.Nick == "" {
		return c, fmt.Errorf("RADIOBOT_NICK inválido: %q", c.Nick)
	}
	return c, nil
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) (bool, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def, fmt.Errorf("%s: valor booleano inválido %q", key, v)
	}
	return b, nil
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return def, fmt.Errorf("%s: duração inválida %q (use ex.: 30s, 5m, 1h)", key, v)
	}
	return d, nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
