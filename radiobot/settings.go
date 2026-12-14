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
	AnnounceGap     Duration  `json:"announce_gap"`             // intervalo mínimo entre anúncios (0 = toda música)
	AnnounceSongs   int       `json:"announce_songs,omitempty"` // >0: um anúncio a cada N músicas (ignora AnnounceGap)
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
	maxAnnounceGap  = 6 * month
	maxMute         = 24 * time.Hour
	maxTipLen       = 300
	maxTips         = 50

	maxAnnounceSongs = 1000
)

// Unidades longas aceitas no chat: "mês" é sempre 30 dias.
const (
	day   = 24 * time.Hour
	month = 30 * day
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
	if s.AnnounceSongs < 0 {
		s.AnnounceSongs = 0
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

// durationUnits mapeia o que se digita no chat (minúsculo, sem acento) para
// a unidade. "m" é minuto; mês é "mes"/"meses".
var durationUnits = map[string]time.Duration{
	"s": time.Second, "seg": time.Second, "segs": time.Second, "segundo": time.Second, "segundos": time.Second,
	"m": time.Minute, "min": time.Minute, "mins": time.Minute, "minuto": time.Minute, "minutos": time.Minute,
	"h": time.Hour, "hr": time.Hour, "hrs": time.Hour, "hora": time.Hour, "horas": time.Hour,
	"d": day, "dia": day, "dias": day,
	"mes": month, "meses": month,
}

// parseUserDuration aceita o que um humano digita no chat: "30m", "1h30m",
// "90s", "30min", "2h", "1h30", "3d", "2 dias", "1 mês", "1 mes e 15 dias",
// "1,5h" e número puro (= minutos). "0" vale 0.
func parseUserDuration(s string) (time.Duration, bool) {
	s = foldAccents(strings.ToLower(strings.TrimSpace(s)))
	s = strings.NewReplacer(" e ", "", " ", "").Replace(s)
	if s == "" {
		return 0, false
	}
	var total, last time.Duration // last: unidade do termo anterior
	for s != "" {
		i := 0
		for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' || s[i] == ',') {
			i++
		}
		if i == 0 {
			return 0, false
		}
		n, err := strconv.ParseFloat(strings.Replace(s[:i], ",", ".", 1), 64)
		if err != nil || n < 0 {
			return 0, false
		}
		j := i
		for j < len(s) && s[j] >= 'a' && s[j] <= 'z' {
			j++
		}
		unit := time.Minute // número puro = minutos
		switch word := s[i:j]; {
		case word != "":
			u, ok := durationUnits[word]
			if !ok {
				return 0, false
			}
			unit = u
		case last == day: // "1d12" → 12 h
			unit = time.Hour
		case last == time.Minute: // "1m30" → 30 s
			unit = time.Second
		case last != 0 && last != time.Hour: // "1h30" → 30 min; demais, ambíguo
			return 0, false
		}
		v := n * float64(unit)
		if total+time.Duration(v) > 100*12*month || v > float64(100*12*month) { // evita overflow
			return 0, false
		}
		total += time.Duration(v)
		last = unit
		s = s[j:]
	}
	return total.Round(time.Second), true
}

// parseSongCount reconhece "5 músicas", "5musicas", "1 música", "5 mus".
func parseSongCount(s string) (int, bool) {
	s = strings.ReplaceAll(foldAccents(strings.ToLower(strings.TrimSpace(s))), " ", "")
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false
	}
	switch s[i:] {
	case "musica", "musicas", "mus":
	default:
		return 0, false
	}
	n, err := strconv.Atoi(s[:i])
	return n, err == nil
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
