package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"url-shortener/internal/config"
	"url-shortener/internal/http-server/handlers"
	"url-shortener/internal/service"
	"url-shortener/internal/storage/postgres"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(".")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store, err := postgres.New(ctx, cfg.DatabaseURL())
	if err != nil {
		return err
	}
	defer store.Close()
	srv := service.New(store, cfg.AliasLength)
	router := handlers.NewRouter(srv, cfg.AuthUser, cfg.AuthPassword)
	server := &http.Server{Addr: cfg.HTTPServer.Address, Handler: router, ReadTimeout: cfg.HTTPServer.Timeout, WriteTimeout: cfg.HTTPServer.Timeout, IdleTimeout: cfg.HTTPServer.IdleTimeout}
	slog.Info("starting server", "address", cfg.HTTPServer.Address)
	return server.ListenAndServe()
}
