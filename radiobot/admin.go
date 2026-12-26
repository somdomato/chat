package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Comandos de administração (!config): só para quem tem op, admin ou owner
// (@, &, ~) no canal, falando direto do IRC — nunca pela ponte do Telegram,
// onde o "nick" é só texto dentro da mensagem do Matuto e não dá para
// verificar. Funcionam no canal ou em privado ao bot; as respostas vão por
// NOTICE só para quem mandou, para não poluir o canal.

var adminHelp = []string{
	"🔧 !config — mostra a configuração atual · !config reset — volta tudo ao padrão do servidor",
	"🎶 !config anuncios on|off|<tempo>|<N> músicas — anúncio da música: no máximo um a cada <tempo> (min, h, dias, meses; 0 = toda música; máx. 6 meses) ou um a cada N músicas. Ex.: !config anuncios 15m · 2 dias · 5 músicas",
	"💡 !config avisos on|off|<tempo> — mensagens periódicas a cada <tempo> (mín. 5m) · avisos ativo on|off — só quando houver conversa",
	"💡 !config avisos lista|agora|add <texto>|del <nº>|padrao — gerencia as mensagens (placeholders: {site} {stream} {canal} {nick})",
	"🙋 !config pedidos on|off|<tempo> — liga/desliga !pedir; <tempo> = cooldown por pessoa. Ex.: !config pedidos 5m",
	"🤫 !config silencio <tempo>|off — cala anúncios e avisos por um tempo (máx. 24h). Tempo: 30s, 10m, 1h30, 2h, ou número = minutos",
}

func isAdminCommand(cmd string) bool {
	switch cmd {
	case "config", "cfg", "configurar", "conf":
		return true
	}
	return false
}

// handleAdmin roda um !config já autorizado. notice manda uma linha só
// para quem pediu.
func (b *Bot) handleAdmin(who, args string, notice func(string, ...any)) {
	sub, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
	sub = foldAccents(sub)
	rest = strings.TrimSpace(rest)

	switch sub {
	case "", "status", "ver", "mostrar":
		for _, l := range b.statusLines() {
			notice("%s", l)
		}
		notice("Para mudar: !config ajuda")

	case "ajuda", "help", "?":
		for _, l := range adminHelp {
			notice("%s", l)
		}

	case "anuncios", "anuncio", "announce":
		b.adminAnnounce(who, rest, notice)
	case "avisos", "aviso", "dicas", "dica", "tips":
		b.adminTips(who, rest, notice)
	case "pedidos", "pedido", "requests":
		b.adminRequests(who, rest, notice)
	case "silencio", "mudo", "mute", "cala":
		b.adminMute(who, rest, notice)

	case "reset", "padrao", "restaurar":
		b.mu.Lock()
		b.set = defaultSettings(b.cfg)
		b.set.normalize()
		b.resetTipOrderLocked()
		err := saveSettings(b.cfg.StateFile, b.set)
		b.mu.Unlock()
		b.log.Info("config: reset", "por", who)
		if err != nil {
			b.log.Error("salvando estado", "error", err)
			notice("❗ Restaurado, mas não consegui salvar em disco (vale até o próximo restart).")
			return
		}
		notice("✅ Configuração restaurada para o padrão do servidor.")

	default:
		notice("Opção desconhecida \"%s\". Veja: !config ajuda", sub)
	}
}

func (b *Bot) adminAnnounce(who, arg string, notice func(string, ...any)) {
	if arg == "" {
		notice("%s", b.statusLines()[0])
		return
	}
	if on, ok := parseOnOff(arg); ok {
		b.apply(who, "anuncios "+arg, notice, func(s *Settings) string {
			s.Announce = on
			if on {
				return "🎶 Anúncios de música ligados (" + announceText(*s) + ")."
			}
			return "🔇 Anúncios de música desligados (as pedidas continuam sendo anunciadas)."
		})
		return
	}
	if n, ok := parseSongCount(arg); ok {
		if n < 1 || n > maxAnnounceSongs {
			notice("Use: !config anuncios <N> músicas, com N de 1 a %d. Ex.: !config anuncios 5 músicas", maxAnnounceSongs)
			return
		}
		b.apply(who, "anuncios "+arg, notice, func(s *Settings) string {
			s.Announce, s.AnnounceGap, s.AnnounceSongs = true, 0, n
			return "🎶 Anúncios ligados: " + announceText(*s) + "."
		})
		return
	}
	d, ok := parseUserDuration(arg)
	if !ok {
		notice("Use: !config anuncios on|off|<tempo>|<N> músicas (tempo de 0 a 6 meses). Ex.: !config anuncios 15m · 2 dias · 5 músicas")
		return
	}
	if d > maxAnnounceGap {
		notice("%s passa do limite de 6 meses. Ex.: !config anuncios 15m · 2 dias · 5 músicas", humanDuration(d))
		return
	}
	b.apply(who, "anuncios "+arg, notice, func(s *Settings) string {
		s.Announce, s.AnnounceGap, s.AnnounceSongs = true, Duration(d), 0
		return "🎶 Anúncios ligados: " + announceText(*s) + "."
	})
}

func (b *Bot) adminTips(who, arg string, notice func(string, ...any)) {
	sub, rest, _ := strings.Cut(arg, " ")
	rest = strings.TrimSpace(rest)
	switch foldAccents(sub) {
	case "":
		notice("%s", b.statusLines()[1])
		return

	case "ativo", "conversa", "so-ativo":
		on, ok := parseOnOff(rest)
		if !ok {
			notice("Use: !config avisos ativo on|off")
			return
		}
		b.apply(who, "avisos ativo "+rest, notice, func(s *Settings) string {
			s.TipsOnlyActive = on
			if on {
				return "💡 Avisos só sairão se alguém tiver conversado desde o último."
			}
			return "💡 Avisos sairão mesmo com o canal parado."
		})
		return

	case "lista", "listar", "ls":
		tips := b.currentTips()
		if len(tips) == 0 {
			notice("Nenhuma mensagem cadastrada.")
			return
		}
		for i, t := range tips {
			notice("%d. %s", i+1, t)
		}
		return

	case "agora", "ja", "now":
		tip, ok := b.forceTip()
		if !ok {
			notice("Nenhuma mensagem cadastrada (ou o bot não está no canal).")
			return
		}
		b.say(b.cfg.Channel, tip)
		return

	case "add", "adicionar", "novo", "nova":
		if rest == "" {
			notice("Use: !config avisos add <texto>")
			return
		}
		if len(rest) > maxTipLen {
			notice("Mensagem longa demais (máx. %d caracteres).", maxTipLen)
			return
		}
		b.apply(who, "avisos add", notice, func(s *Settings) string {
			if s.CustomTips == nil {
				s.CustomTips = append([]string(nil), b.baseTips...)
			}
			if len(s.CustomTips) >= maxTips {
				return fmt.Sprintf("❌ Limite de %d mensagens atingido; remova alguma antes (!config avisos del <nº>).", maxTips)
			}
			s.CustomTips = append(s.CustomTips, rest)
			b.resetTipOrderLocked()
			return fmt.Sprintf("✅ Mensagem nº %d adicionada.", len(s.CustomTips))
		})
		return

	case "del", "rm", "remover", "apagar":
		n, err := strconv.Atoi(rest)
		if err != nil || n < 1 {
			notice("Use: !config avisos del <nº> (veja os nºs com !config avisos lista)")
			return
		}
		b.apply(who, "avisos del "+rest, notice, func(s *Settings) string {
			if s.CustomTips == nil {
				s.CustomTips = append([]string(nil), b.baseTips...)
			}
			if n > len(s.CustomTips) {
				return fmt.Sprintf("❌ Não existe a mensagem nº %d (há %d).", n, len(s.CustomTips))
			}
			removed := s.CustomTips[n-1]
			s.CustomTips = append(s.CustomTips[:n-1:n-1], s.CustomTips[n:]...)
			b.resetTipOrderLocked()
			return fmt.Sprintf("🚮 Removida: %s", removed)
		})
		return

	case "padrao", "original", "reset":
		b.apply(who, "avisos padrao", notice, func(s *Settings) string {
			s.CustomTips = nil
			b.resetTipOrderLocked()
			return fmt.Sprintf("✅ Mensagens restauradas do arquivo do servidor (%d).", len(b.baseTips))
		})
		return
	}

	if on, ok := parseOnOff(arg); ok {
		b.apply(who, "avisos "+arg, notice, func(s *Settings) string {
			s.Tips = on
			if on {
				return "💡 Avisos ligados: a cada " + humanDuration(s.TipsInterval.D()) + "."
			}
			return "🔇 Avisos desligados."
		})
		return
	}
	d, ok := parseUserDuration(arg)
	if ok && d == 0 {
		b.apply(who, "avisos 0", notice, func(s *Settings) string {
			s.Tips = false
			return "🔇 Avisos desligados."
		})
		return
	}
	if !ok || d < minTipsInterval || d > maxInterval {
		notice("Use: !config avisos on|off|<tempo> (de 5m a 24h). Ex.: !config avisos 30m — ou !config ajuda")
		return
	}
	b.apply(who, "avisos "+arg, notice, func(s *Settings) string {
		s.Tips, s.TipsInterval = true, Duration(d)
		return "💡 Avisos ligados: a cada " + humanDuration(d) + "."
	})
}

func (b *Bot) adminRequests(who, arg string, notice func(string, ...any)) {
	if arg == "" {
		notice("%s", b.statusLines()[2])
		return
	}
	if on, ok := parseOnOff(arg); ok {
		b.apply(who, "pedidos "+arg, notice, func(s *Settings) string {
			s.Requests = on
			if on {
				return "🙋 Pedidos pelo chat liberados."
			}
			return "⛔ Pedidos pelo chat pausados (busca continua funcionando)."
		})
		return
	}
	d, ok := parseUserDuration(arg)
	if !ok || d > maxInterval {
		notice("Use: !config pedidos on|off|<cooldown> (0 a 24h). Ex.: !config pedidos 5m")
		return
	}
	b.apply(who, "pedidos "+arg, notice, func(s *Settings) string {
		s.Requests, s.RequestCooldown = true, Duration(d)
		if d == 0 {
			return "🙋 Pedidos liberados, sem cooldown por pessoa (o teto global de 8/min continua)."
		}
		return "🙋 Pedidos liberados: cada pessoa pode pedir uma a cada " + humanDuration(d) + "."
	})
}

func (b *Bot) adminMute(who, arg string, notice func(string, ...any)) {
	if arg == "" {
		notice("%s", b.statusLines()[3])
		return
	}
	if on, ok := parseOnOff(arg); ok && !on {
		b.apply(who, "silencio off", notice, func(s *Settings) string {
			s.MutedUntil = time.Time{}
			return "🔊 Silêncio encerrado: anúncios e avisos voltam ao normal."
		})
		return
	}
	d, ok := parseUserDuration(arg)
	if !ok || d < time.Minute || d > maxMute {
		notice("Use: !config silencio <tempo>|off (de 1m a 24h). Ex.: !config silencio 2h")
		return
	}
	b.apply(who, "silencio "+arg, notice, func(s *Settings) string {
		s.MutedUntil = b.now().Add(d)
		return "🤫 Anúncios e avisos em silêncio por " + humanDuration(d) + " (comandos continuam respondendo)."
	})
}

// apply muda as Settings sob o mutex, persiste e responde. f devolve a
// mensagem de confirmação; se ela começar com ❌ nada é salvo.
func (b *Bot) apply(who, what string, notice func(string, ...any), f func(*Settings) string) {
	b.mu.Lock()
	next := b.set
	next.CustomTips = append([]string(nil), b.set.CustomTips...)
	if b.set.CustomTips == nil {
		next.CustomTips = nil
	}
	msg := f(&next)
	if strings.HasPrefix(msg, "❌") {
		b.mu.Unlock()
		notice("%s", msg)
		return
	}
	b.set = next
	err := saveSettings(b.cfg.StateFile, next)
	b.mu.Unlock()

	b.log.Info("config alterada", "por", who, "comando", what)
	if err != nil {
		b.log.Error("salvando estado", "file", b.cfg.StateFile, "error", err)
		msg += " ❗ (não consegui salvar em disco: vale até o próximo restart)"
	} else if b.cfg.StateFile == "" {
		msg += " (sem RADIOBOT_STATE_FILE: vale até o próximo restart)"
	}
	notice("%s", msg)
}

// statusLines: [0] anúncios, [1] avisos, [2] pedidos, [3] silêncio.
func (b *Bot) statusLines() []string {
	b.mu.Lock()
	s := b.set
	now := b.now()
	nTips := len(b.tipsLocked())
	custom := s.CustomTips != nil
	b.mu.Unlock()

	ann := "🎶 Anúncios: só músicas pedidas"
	if s.Announce {
		ann = "🎶 Anúncios: ligados, " + announceText(s) + " (pedidos saem sempre)"
	}

	tips := "💡 Avisos: desligados"
	if s.Tips {
		tips = "💡 Avisos: a cada " + humanDuration(s.TipsInterval.D())
		if s.TipsOnlyActive {
			tips += ", só se houver conversa"
		} else {
			tips += ", mesmo com o canal parado"
		}
	}
	src := "do arquivo do servidor"
	if custom {
		src = "personalizadas"
	}
	tips += fmt.Sprintf(" · %d mensagens (%s)", nTips, src)

	req := "🙋 Pedidos: pausados"
	if s.Requests {
		req = "🙋 Pedidos: liberados, cooldown " + humanDuration(s.RequestCooldown.D()) + " por pessoa"
	}

	mute := "🔊 Silêncio: não"
	if now.Before(s.MutedUntil) {
		mute = "🤫 Silêncio: por mais " + humanDuration(s.MutedUntil.Sub(now))
	}
	return []string{ann, tips, req, mute}
}

func announceText(s Settings) string {
	switch {
	case s.AnnounceSongs == 1:
		return "toda música"
	case s.AnnounceSongs > 1:
		return fmt.Sprintf("um a cada %d músicas", s.AnnounceSongs)
	}
	return gapText(s.AnnounceGap.D())
}

func gapText(d time.Duration) string {
	if d <= 0 {
		return "toda música"
	}
	return "no máximo um a cada " + humanDuration(d)
}
