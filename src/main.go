package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"fncleaner/src/web"
)

func main() {
	port := os.Getenv("FNCLEANER_PORT")
	if port == "" {
		port = "39280"
	}

	// Ensure data directory exists
	dataDir := os.Getenv("FNCLEANER_DATA_DIR")
	if dataDir == "" {
		dataDir = "/var/lib/fncleaner"
	}
	os.MkdirAll(dataDir+"/backups", 0755)
	os.MkdirAll(dataDir+"/history", 0755)

	server := web.NewServer()

	addr := fmt.Sprintf(":%s", port)
	log.Printf("fncleaner server starting on http://localhost%s", addr)

	if err := http.ListenAndServe(addr, server); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
