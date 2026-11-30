package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"city_node/internal/actor"
	"city_node/internal/auth"
	"city_node/internal/server"
	"city_node/internal/store"
)

type Config struct {
	ListenAddr     string `json:"listen_addr"`
	PublicWsURL    string `json:"public_ws_url"`
	DefenseBaseURL string `json:"defense_base_url"`
	DataDir        string `json:"data_dir"`
	TokenSecret    string `json:"token_secret"`
	TickIntervalMs int    `json:"tick_interval_ms"`
	NodeID         string `json:"node_id"`
}

func loadConfig(path string) Config {
	cfg := Config{
		ListenAddr:     ":18080",
		DefenseBaseURL: "http://127.0.0.1:18081",
		DataDir:        "./data/cities",
		TokenSecret:    "yunjian-dev-secret-change-in-prod",
		TickIntervalMs: 3000,
		NodeID:         "yunjian-city-node-1",
	}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if v := os.Getenv("CITY_NODE_LISTEN"); v != "" {
		cfg.ListenAddr = v
	}
	if v := os.Getenv("CITY_NODE_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("CITY_NODE_TOKEN_SECRET"); v != "" {
		cfg.TokenSecret = v
	}
	if v := os.Getenv("DEFENSE_NODE_URL"); v != "" {
		cfg.DefenseBaseURL = v
	}
	return cfg
}

func main() {
	cfgPath := flag.String("f", "etc/city_node.json", "path to city_node config file")
	flag.Parse()

	cfg := loadConfig(*cfgPath)
	st, err := store.NewFileStore(cfg.DataDir)
	if err != nil {
		log.Fatalf("city_node event=store_init_failed err=%v", err)
	}
	hub, err := actor.NewCityHub(st, time.Duration(cfg.TickIntervalMs)*time.Millisecond)
	if err != nil {
		log.Fatalf("city_node event=hub_init_failed err=%v", err)
	}

	tokens := auth.NewTokenManager(cfg.TokenSecret, 24*time.Hour)
	srv := server.NewServer(cfg.NodeID, cfg.PublicWsURL, tokens, hub)
	srv.SetDefenseBaseURL(cfg.DefenseBaseURL)

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("city_node event=listening node_id=%s addr=%s data_dir=%s", cfg.NodeID, cfg.ListenAddr, cfg.DataDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("city_node event=listen_failed err=%v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	log.Printf("city_node event=shutdown_signal signal=%s", sig.String())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	hub.Shutdown()
	log.Printf("city_node event=shutdown_complete")
}
