package web

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"fncleaner/src/cleaner"
	"fncleaner/src/scanner"
)

// Server is the HTTP server for the fncleaner API and UI.
type Server struct {
	scanner *scanner.Scanner
	cleaner *cleaner.Cleaner
	mux     *http.ServeMux
}

// NewServer creates a new Server.
func NewServer() *Server {
	backupDir := os.Getenv("FNCLEANER_DATA_DIR")
	if backupDir == "" {
		backupDir = "/var/lib/fncleaner"
	}

	s := &Server{
		scanner: scanner.New(),
		cleaner: cleaner.New(backupDir + "/backups"),
		mux:     http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

// registerRoutes registers all API and static routes.
func (s *Server) registerRoutes() {
	// API routes
	s.mux.HandleFunc("/api/overview", s.handleOverview)
	s.mux.HandleFunc("/api/scan", s.handleScan)
	s.mux.HandleFunc("/api/scan/", s.handleScanByID)
	s.mux.HandleFunc("/api/clean", s.handleClean)
	s.mux.HandleFunc("/api/clean/", s.handleCleanByID)
	s.mux.HandleFunc("/api/history", s.handleHistory)
	s.mux.HandleFunc("/api/categories", s.handleCategories)

	// Static file serving (frontend)
	s.mux.Handle("/", StaticHandler())
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Logging
	log.Printf("%s %s", r.Method, r.URL.Path)

	s.mux.ServeHTTP(w, r)
}

// jsonResponse writes a JSON response.
func jsonResponse(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// jsonError writes a JSON error response.
func jsonError(w http.ResponseWriter, status int, message string) {
	jsonResponse(w, status, map[string]string{"error": message})
}

// getCleaner returns the cleaner instance.
func (s *Server) getCleaner() *cleaner.Cleaner {
	return s.cleaner
}

// extractID extracts an ID from a URL path like /api/scan/{id} or /api/scan/{id}/results
func extractID(path, prefix string) string {
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return ""
}
