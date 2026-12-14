package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Settings são as opções que ops/owners do canal mudam em tempo de execução
// com !config (veja admin.go). Os valores iniciais vêm das variáveis
// RADIOBOT_* (Config); o que for mudado por comando é salvo em
// RADIOBOT_STATE_FILE e tem precedência sobre o ambiente até um
// "!config reset".
type Settings struct {
	Announce        bool      `json:"announce"`
	AnnounceGap     Duration  `json:"announce_gap"` // intervalo mínimo entre anúncios (0 = toda música)
	Tips            bool      `json:"tips"`
	TipsInterval    Duration  `json:"tips_interval"`
	TipsOnlyActive  bool      `json:"tips_only_active"`
	Requests        bool      `json:"requests"`
	RequestCooldown Duration  `json:"request_cooldown"`
	MutedUntil      time.Time `json:"muted_until"`
	// CustomTips substitui as mensagens do arquivo/embutidas quando não é
	// nil (editado com "!config avisos add/del").
	CustomTips []string `json:"custom_tips,omitempty"`
}

// Limites aceitos pelos comandos — protegem o canal de um op distraído
// ("avisos 10s") e o site de pedidos em massa.
const (
	minTipsInterval = 5 * time.Minute
	maxInterval     = 24 * time.Hour
	maxAnnounceGap  = 6 * time.Hour
	maxMute         = 24 * time.Hour
	maxTipLen       = 300
	maxTips         = 50
)

func defaultSettings(cfg Config) Settings {
	return Settings{
		Announce:        cfg.Announce,
		Tips:            cfg.TipsInterval > 0,
		TipsInterval:    Duration(cfg.TipsInterval),
		TipsOnlyActive:  cfg.TipsOnlyIfAlive,
		Requests:        true,
		RequestCooldown: Duration(cfg.RequestCooldown),
	}
}

// normalize garante valores utilizáveis mesmo vindos de um arquivo editado
// à mão: se TipsInterval for 0 (env "0"), as dicas ficam desligadas.
func (s *Settings) normalize() {
	if s.TipsInterval <= 0 {
		s.TipsInterval = Duration(20 * time.Minute)
		s.Tips = false
	}
	if s.AnnounceGap < 0 {
		s.AnnounceGap = 0
	}
	if s.RequestCooldown < 0 {
		s.RequestCooldown = 0
	}
}

// loadSettings lê o arquivo de estado; ausente = padrões do ambiente.
func loadSettings(path string, def Settings) (Settings, bool, error) {
	if path == "" {
		return def, false, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return def, false, nil
	}
	if err != nil {
		return def, false, err
	}
	s := def // campos ausentes no arquivo ficam com o padrão
	if err := json.Unmarshal(data, &s); err != nil {
		return def, false, fmt.Errorf("%s: %w", path, err)
	}
	s.normalize()
	return s, true, nil
}

// saveSettings grava de forma atômica (arquivo temporário + rename), para
// um crash no meio nunca deixar JSON pela metade.
func saveSettings(path string, s Settings) error {
	if path == "" {
		return nil
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".radiobot-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Duration é um time.Duration que vira "20m0s" no JSON (legível para quem
// abrir o arquivo de estado na VPS).
type Duration time.Duration

func (d Duration) D() time.Duration { return time.Duration(d) }

func (d Duration) MarshalText() ([]byte, error) { return []byte(time.Duration(d).String()), nil }

func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return err
	}
	*d = Duration(v)
	return nil
}

// parseUserDuration aceita o que um humano digita no chat: "30m", "1h30m",
// "90s", "30min", "2h", "1h30" e número puro (= minutos). "0" vale 0.
func parseUserDuration(s string) (time.Duration, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n < 0 {
			return 0, false
		}
		return time.Duration(n) * time.Minute, true
	}
	r := strings.NewReplacer("minutos", "m", "minuto", "m", "mins", "m", "min", "m",
		"horas", "h", "hora", "h", "segundos", "s", "segundo", "s", "seg", "s", " ", "")
	s = r.Replace(s)
	if strings.HasSuffix(s, "h") || strings.HasSuffix(s, "m") || strings.HasSuffix(s, "s") {
		// já tem unidade no fim
	} else if strings.Contains(s, "h") {
		s += "m" // "1h30" → "1h30m"
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, false
	}
	return d, true
}

// parseOnOff aceita on/off em português e inglês.
func parseOnOff(s string) (on, ok bool) {
	switch foldAccents(strings.TrimSpace(s)) {
	case "on", "ligar", "liga", "ligado", "sim", "s", "true", "ativar":
		return true, true
	case "off", "desligar", "desliga", "desligado", "nao", "n", "false", "desativar":
		return false, true
	}
	return false, false
}
