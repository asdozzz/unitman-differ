// Package server implements the HTTP API and serves the embedded web UI.
package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"

	"github.com/asdozzz/unitman-differ/internal/workspace"
)

type Server struct {
	ws *workspace.Workspace
}

type projectResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Git  bool   `json:"git"`
}

// New builds the HTTP handler for the given workspace.
func New(ws *workspace.Workspace) http.Handler {
	s := &Server{ws: ws}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/projects", s.handleProjects)
	mux.HandleFunc("GET /api/files", s.handleFiles)
	mux.HandleFunc("GET /api/file", s.handleFile)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.ws.Projects()
	if err != nil {
		writeWorkspaceError(w, err)
		return
	}
	resp := struct {
		Projects []projectResponse `json:"projects"`
	}{Projects: make([]projectResponse, 0, len(projects))}
	for _, p := range projects {
		resp.Projects = append(resp.Projects, projectResponse{ID: p.ID, Name: p.Name, Git: p.HasGit})
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	project := query.Get("project")
	if project == "" {
		writeError(w, http.StatusBadRequest, "missing project")
		return
	}
	rel, entries, err := s.ws.ListDir(project, query.Get("path"))
	if err != nil {
		writeWorkspaceError(w, err)
		return
	}
	resp := struct {
		Path    string            `json:"path"`
		Entries []workspace.Entry `json:"entries"`
	}{Path: rel, Entries: entries}
	if resp.Entries == nil {
		resp.Entries = []workspace.Entry{}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	project, relPath := query.Get("project"), query.Get("path")
	if project == "" || relPath == "" {
		writeError(w, http.StatusBadRequest, "missing project or path")
		return
	}
	preview, err := s.ws.Preview(project, relPath)
	if err != nil {
		writeWorkspaceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func writeWorkspaceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, workspace.ErrInvalidPath):
		writeError(w, http.StatusBadRequest, "invalid path")
	case errors.Is(err, workspace.ErrWrongType):
		writeError(w, http.StatusBadRequest, "wrong file type")
	case errors.Is(err, fs.ErrNotExist):
		writeError(w, http.StatusNotFound, "not found")
	default:
		log.Printf("request error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}
