package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/aryanmaurya1/vmpire/internal/api"
	"github.com/aryanmaurya1/vmpire/internal/kube"
)

//go:embed web/dist
var webFS embed.FS

func main() {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	kubeClient, err := kube.NewClient()
	if err != nil {
		log.Fatalf("failed to initialize kubernetes client: %v", err)
	}

	username := os.Getenv("VMPIRE_USERNAME")
	if username == "" {
		username = "admin"
	}
	password := os.Getenv("VMPIRE_PASSWORD")
	if password == "" {
		password = "admin"
		log.Printf("WARNING: VMPIRE_PASSWORD not set, using default credentials (%s / admin)", username)
	}

	authCfg, err := api.NewAuthConfig(username, password, os.Getenv("VMPIRE_SESSION_SECRET"))
	if err != nil {
		log.Fatalf("failed to initialize auth config: %v", err)
	}

	mux := http.NewServeMux()
	apiServer := api.NewServer(kubeClient, authCfg)
	apiServer.RegisterRoutes(mux)

	staticSub, err := fs.Sub(webFS, "web/dist")
	if err != nil {
		log.Fatalf("failed to load embedded web assets: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticSub)))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.SecurityHeaders(mux),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("vmpire listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down vmpire")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
