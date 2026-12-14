// Command radiobot é o bot IRC da Rádio Som do Mato: anuncia no canal a
// música que está tocando, manda mensagens periódicas de ajuda/incentivo e
// faz a ponte chat → rádio (buscar músicas e fazer pedidos via a API do
// site). Configuração por variáveis RADIOBOT_* — veja docs/RADIOBOT.md.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := loadConfig()
	if err != nil {
		slog.Error("configuração inválida", "error", err)
		os.Exit(2)
	}
	bot, err := NewBot(cfg, newRadioClient(cfg.APIURL))
	if err != nil {
		slog.Error("iniciando bot", "error", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("radiobot iniciando",
		"server", cfg.Server, "tls", cfg.TLS, "nick", cfg.Nick, "channel", cfg.Channel,
		"api", cfg.APIURL, "sasl", cfg.Password != "", "dry_run", cfg.DryRun)

	go bot.RunAnnouncer(ctx)
	go bot.RunTips(ctx)

	// Reconexão com backoff exponencial (10s → 5min). O mínimo de 10s também
	// protege do login-throttling do Ergo (poucas tentativas de SASL por
	// minuto) se a senha estiver errada.
	backoff := 10 * time.Second
	for {
		start := time.Now()
		err := runSession(ctx, cfg, bot)
		if ctx.Err() != nil {
			slog.Info("encerrando")
			return
		}
		if time.Since(start) > 5*time.Minute {
			backoff = 10 * time.Second // sessão estável: zera o backoff
		}
		if err == nil {
			err = errors.New("sessão encerrada")
		}
		slog.Warn("desconectado; reconectando", "error", err, "em", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > 5*time.Minute {
			backoff = 5 * time.Minute
		}
	}
}
