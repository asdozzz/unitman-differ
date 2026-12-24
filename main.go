package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/asdozzz/unitman-differ/internal/config"
	"github.com/asdozzz/unitman-differ/internal/server"
	"github.com/asdozzz/unitman-differ/internal/workspace"
)

func main() {
	cfg, err := config.Load(os.Args[1:], os.Getenv)
	if err != nil {
		log.Fatalf("configuration: %v", err)
	}
	ws, err := workspace.Open(cfg.Dir)
	if err != nil {
		log.Fatalf("workspace: %v", err)
	}
	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           server.New(ws),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("unitman-differ: browsing %s at http://%s", ws.Root, cfg.Addr())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
