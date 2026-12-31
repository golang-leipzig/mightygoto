// Command mtyd runs the mightygoto API and renders the static site.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/golang-leipzig/mightygoto/internal/api"
	"github.com/golang-leipzig/mightygoto/internal/render"
	"github.com/golang-leipzig/mightygoto/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	data := flag.String("data", "data", "data directory")
	out := flag.String("out", "out", "static site output directory")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	for _, d := range []string{*data, *out} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			slog.Error("mkdir", "dir", d, "err", err)
			os.Exit(1)
		}
	}
	db, err := store.Load(filepath.Join(*data, "db.json"))
	if err != nil {
		slog.Error("load db", "err", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.New(db, *out).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	if paths, err := render.Write(db, *out); err != nil {
		slog.Error("initial render failed", "err", err)
	} else {
		slog.Info("site rendered", "paths", len(paths), "out", *out)
	}
	slog.Info("listening", "addr", "http://"+*addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("serve", "err", err)
		os.Exit(1)
	}
}
