package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"relayclock/internal/api"
	"relayclock/internal/journal"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP listen address")
	data := flag.String("data", "./trials", "directory for trial data (one server per directory)")
	flag.Parse()

	store, err := journal.Open(*data)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              *addr,
		Handler:           api.Handler(store),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	log.Printf("RelayClock listening on %s", *addr)
	log.Fatal(server.ListenAndServe())
}
