package main

import (
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/iacp/gateway/pkg/proxy"
)

func main() {
	cfg := proxy.Config{
		Port:            getEnv("IACP_PORT", "8080"),
		UpstreamBaseURL: getEnv("IACP_UPSTREAM_URL", "https://api.groq.com/openai/v1"),
		UpstreamAPIKey:  getEnv("IACP_UPSTREAM_KEY", ""),
		UpstreamModel:   getEnv("IACP_UPSTREAM_MODEL", "llama-3.1-8b-instant"),
	}

	if cfg.UpstreamAPIKey == "" {
		log.Println("[WARNING] IACP_UPSTREAM_KEY not set. Set it to forward requests to your LLM provider.")
	}

	handler := proxy.NewGatewayHandler(cfg)

	mux := http.NewServeMux()
	mux.Handle("/", handler)

	log.Printf("IACP Gateway v0.1.0 starting on :%s -> %s", cfg.Port, cfg.UpstreamBaseURL)

	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return i
}
