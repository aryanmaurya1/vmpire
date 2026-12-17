package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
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

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("vmpire listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
