package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/ayus-10/zeroku/internal/deployer"
)

func (s *Server) ListAppsHandler(w http.ResponseWriter, r *http.Request) {
	apps := s.store.GetAppSummaryList()

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(apps); err != nil {
		log.Printf("encode apps response: %v", err)
	}
}

func (s *Server) GetAppHandler(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	app := s.store.GetApp(appName)
	if app == nil {
		http.Error(w, "app not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(app); err != nil {
		log.Printf("encode app response: %v", err)
	}
}

func (s *Server) StopAppHandler(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")

	rel, err := s.store.CurrentRelease(appName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	fw := newFlushWriter(w)
	ctx := context.Background()

	fw.Printf("===> stopping %s (release %d)\n", appName, rel.ID)

	if err := deployer.StopContainer(ctx, fw, rel.Container); err != nil {
		fw.Printf("ERROR: stop container: %v\n", err)
		return
	}

	if err := s.store.StopRelease(appName, rel.ID); err != nil {
		fw.Printf("ERROR: stop release: %v\n", err)
		return
	}

	fw.Printf("===> updating proxy\n")
	syncCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.syncProxy(syncCtx); err != nil {
		fw.Printf("ERROR: sync proxy: %v\n", err)
		return
	}

	fw.Printf("===> stopped\n")
}
