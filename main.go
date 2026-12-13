package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/memayankjoshi/IACP/pkg/proxy"
)

func main() {
	port := flag.String("port", getEnv("IACP_PORT", "8080"), "port to listen on (env IACP_PORT)")
	host := flag.String("host", getEnv("IACP_HOST", "127.0.0.1"), "host/interface to bind (env IACP_HOST)")
	flag.Parse()
	upstreamURL := getEnv("IACP_UPSTREAM_URL", "https://api.groq.com/openai/v1")
	upstreamKey := getEnv("IACP_UPSTREAM_KEY", "")
	upstreamModel := getEnv("IACP_UPSTREAM_MODEL", "llama-3.1-8b-instant")
	enableTranspile := getEnvBool("IACP_ENABLE_TRANSPILE", false)
	enableFinOps := getEnvBool("IACP_ENABLE_FINOPS", true)
	schemaLockDepth := getEnvInt("IACP_SCHEMA_LOCK_DEPTH", 4)

	if upstreamKey == "" {
		log.Println("[WARNING] IACP_UPSTREAM_KEY not set. Set it to forward requests to your LLM provider.")
	}

	cfg := proxy.Config{
		Port:            *port,
		AuthToken:       os.Getenv("IACP_AUTH_TOKEN"),
		UpstreamBaseURL: upstreamURL,
		UpstreamAPIKey:  upstreamKey,
		UpstreamModel:   upstreamModel,
		EnableTranspile: enableTranspile,
		EnableFinOps:    enableFinOps,
		SchemaLockDepth: schemaLockDepth,
		StrictSchema:    getEnvBool("IACP_STRICT_SCHEMA", false),
	}

	handler := proxy.NewGatewayHandler(cfg)

	mux := http.NewServeMux()
	mux.Handle("/", handler)

	addr := net.JoinHostPort(*host, cfg.Port)

	log.Println("============================================")
	log.Println("  IACP Gateway v0.2.0 (Go)")
	log.Println("============================================")
	log.Printf("  Listening on:    %s", addr)
	log.Printf("  Upstream URL:    %s", cfg.UpstreamBaseURL)
	log.Printf("  Inbound auth:    %v", cfg.AuthToken != "")
	log.Printf("  Model:           %s", cfg.UpstreamModel)
	log.Printf("  Transpile:       %v", cfg.EnableTranspile)
	log.Printf("  Strict Schema:   %v", cfg.StrictSchema)
	log.Printf("  FinOps Logging:  %v", cfg.EnableFinOps)
	log.Printf("  Schema Lock:     depth=%d", cfg.SchemaLockDepth)
	log.Println("============================================")
	log.Println("  Endpoints:")
	log.Println("    /health              - Health check")
	log.Println("    /v1/chat/completions - OpenAI-compatible proxy")
	log.Println("    /v1/stats            - FinOps analytics")
	log.Println("============================================")
	log.Printf("Starting IACP Gateway on %s...", addr)

	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v == "true" || v == "1" || v == "yes"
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
