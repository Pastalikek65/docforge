package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Pastalikek65/docforge/internal/livereload"
	"github.com/Pastalikek65/docforge/internal/server"
	"github.com/Pastalikek65/docforge/internal/watch"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "docforge: %v\n", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func run() error {
	dir := flag.String("dir", envOr("DOCFORGE_DIR", "./docs"), "markdown docs directory")
	bind := flag.String("bind", envOr("DOCFORGE_BIND", "127.0.0.1"), "listen address")
	port := flag.String("port", envOr("DOCFORGE_PORT", "8080"), "listen port")
	title := flag.String("title", envOr("DOCFORGE_TITLE", "Documentation"), "site title")
	noLiveReload := flag.Bool("no-livereload", envOr("DOCFORGE_NO_LIVERELOAD", "") == "1", "disable live reload")
	flag.Parse()

	liveReload := !*noLiveReload
	logger := log.New(os.Stderr, "docforge ", log.LstdFlags)

	hub := livereload.NewHub()
	srv, err := server.New(server.Config{
		DocsRoot:   *dir,
		Title:      *title,
		Hub:        hub,
		LiveReload: liveReload,
		Logf:       logger.Printf,
	})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	if liveReload {
		w, werr := watch.New(*dir, func() {
			if rerr := srv.Reload(); rerr != nil {
				logger.Printf("reload failed: %v", rerr)
				return
			}
			hub.Reload()
		}, logger.Printf)
		if werr != nil {
			return fmt.Errorf("watcher: %w", werr)
		}
		go w.Run(ctx)
	}

	httpSrv := &http.Server{
		Addr:              *bind + ":" + *port,
		Handler:           srv,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		logger.Printf("shutting down")
		shutdownCtx, sc := context.WithTimeout(context.Background(), 5*time.Second)
		defer sc()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	logger.Printf("serving %s at http://%s%s (live reload: %v)", *dir, *bind, ":"+*port, liveReload)
	err = httpSrv.ListenAndServe()
	cancel()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
