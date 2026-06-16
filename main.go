// Command depsync is the offline dependency downloader: fetch npm/maven/pypi/go
// dependencies on an internet-connected machine, then push them to an intranet
// Artifact Keeper instance via its REST API. This is the Go rewrite of the
// previous Bun/TypeScript backend (src/server.ts).
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"

	"depsync/internal/config"
	"depsync/internal/server"
)

func main() {
	cfg := config.Load()

	// CLI flag overrides env, which overrides the persisted config.
	port := cfg.Port
	if env := os.Getenv("PORT"); env != "" {
		if p, err := strconv.Atoi(env); err == nil {
			port = p
		}
	}
	flagPort := flag.Int("port", port, "HTTP listen port")
	flag.Parse()
	if *flagPort != 0 {
		port = *flagPort
	}
	if port == 0 {
		port = 18080
	}

	// Hand the embedded SPA assets to the server package.
	server.EmbeddedAssets = embeddedFS()

	handler := server.New(port)
	addr := fmt.Sprintf(":%d", port)

	banner := `
╭───────────────────────────────────────────────╮
│  DepSync  —  offline dependency downloader     │
│  http://localhost:` + padPort(port) + `            │
│  ak: artifact-keeper-api (REST)                │
╰───────────────────────────────────────────────╯`
	fmt.Println(banner)

	srv := &http.Server{
		Addr:    addr,
		Handler: handler,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// padPort right-aligns the port into a fixed field for the banner.
func padPort(port int) string {
	s := strconv.Itoa(port)
	for len(s) < 5 {
		s = " " + s
	}
	return s
}
