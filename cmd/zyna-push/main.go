package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/markovsdima/zyna-push/internal/apns"
	"github.com/markovsdima/zyna-push/internal/config"
	"github.com/markovsdima/zyna-push/internal/fcm"
	"github.com/markovsdima/zyna-push/internal/gateway"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to YAML config")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Error("load config", "err", err)
		os.Exit(1)
	}

	apnsClient, err := apns.New(cfg.APNs)
	if err != nil {
		log.Error("init apns", "err", err)
		os.Exit(1)
	}

	var fcmClient *fcm.Client
	if cfg.FCM.Enabled() {
		fcmClient, err = fcm.New(cfg.FCM)
		if err != nil {
			log.Error("init fcm", "err", err)
			os.Exit(1)
		}
	}

	h := gateway.New(apnsClient, fcmClient, gateway.Options{
		APNsAppID: cfg.APNs.AppID,
		FCMAppID:  cfg.FCM.AppID,
	}, log)
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           h.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info("listening", "addr", cfg.Listen, "apns_production", cfg.APNs.Production, "fcm_enabled", cfg.FCM.Enabled())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("shutdown", "err", err)
	}
}
