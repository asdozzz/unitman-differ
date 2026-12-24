// Package server implements the HTTP API and serves the embedded web UI.
package server

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/asdozzz/unitman-differ/internal/filetype"
	"github.com/asdozzz/unitman-differ/internal/gitview"
	"github.com/asdozzz/unitman-differ/internal/safefs"
	"github.com/asdozzz/unitman-differ/internal/search"
	"github.com/asdozzz/unitman-differ/internal/workspace"
	"github.com/asdozzz/unitman-differ/internal/zipstream"
	"github.com/asdozzz/unitman-differ/web"
)

type Server struct {
	ws  *workspace.Workspace
	git *gitview.Service
}

type projectResponse struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Git    bool   `json:"git"`
	Branch string `json:"branch,omitempty"`
}

// New builds the HTTP handler for the given workspace.
func New(ws *workspace.Workspace) http.Handler {
	s := &Server{ws: ws, git: gitview.New()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /static/{file}", s.handleStatic)
	mux.HandleFunc("GET /api/projects", s.handleProjects)
	mux.HandleFunc("GET /api/files", s.handleFiles)
	mux.HandleFunc("GET /api/file", s.handleFile)
	mux.HandleFunc("GET /api/raw", s.handleRaw)
	mux.HandleFunc("GET /api/download", s.handleDownload)
	mux.HandleFunc("GET /api/zip", s.handleZip)
	mux.HandleFunc("GET /api/search", s.handleSearch)
	mux.HandleFunc("GET /api/changes", s.handleChanges)
	mux.HandleFunc("GET /api/diff", s.handleDiff)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(web.Assets, "index.html")
	if err != nil {
		log.Printf("read embedded index.html: %v", err)
		writeMessage(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		log.Printf("write index.html: %v", err)
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, "ok\n"); err != nil {
		log.Printf("write healthz: %v", err)
	}
}

func validStaticName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 {
			if !isAlnum {
				return false
			}
			continue
		}
		if !isAlnum && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

func staticContentType(name string) string {
	switch filepath.Ext(name) {
	case ".mjs", ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	default:
		return mime.TypeByExtension(filepath.Ext(name))
	}
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if !validStaticName(name) {
		writeMessage(w, r, http.StatusNotFound, "error.notFound")
		return
	}
	data, err := fs.ReadFile(web.Assets, "static/"+name)
	if err != nil {
		writeMessage(w, r, http.StatusNotFound, "error.notFound")
		return
	}
	contentType := staticContentType(name)
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		log.Printf("write static %s: %v", name, err)
	}
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.ws.Projects()
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	resp := struct {
		Projects []projectResponse `json:"projects"`
	}{Projects: make([]projectResponse, 0, len(projects))}
	for _, p := range projects {
		item := projectResponse{ID: p.ID, Name: p.Name, Git: p.HasGit}
		if p.HasGit {
			item.Branch = s.git.Branch(r.Context(), p.Dir)
		}
		resp.Projects = append(resp.Projects, item)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	project := query.Get("project")
	if project == "" {
		writeMessage(w, r, http.StatusBadRequest, "error.missingProject")
		return
	}
	rel, entries, err := s.ws.ListDir(project, query.Get("path"))
	if err != nil {
		writeWorkspaceError(w, r, err)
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
		writeMessage(w, r, http.StatusBadRequest, "error.missingProjectOrPath")
		return
	}
	preview, err := s.ws.Preview(project, relPath)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleRaw(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	project, relPath := query.Get("project"), query.Get("path")
	if project == "" || relPath == "" {
		writeMessage(w, r, http.StatusBadRequest, "error.missingProjectOrPath")
		return
	}
	f, info, clean, err := s.ws.OpenPath(project, relPath)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	defer f.Close()
	if !info.Mode().IsRegular() {
		writeMessage(w, r, http.StatusBadRequest, "error.notRegularFile")
		return
	}
	header := make([]byte, 512)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		writeWorkspaceError(w, r, err)
		return
	}
	mimeType := filetype.ImageMIME(header[:n])
	if mimeType == "" {
		writeMessage(w, r, http.StatusUnsupportedMediaType, "error.notInlineImage")
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", mimeType)
	http.ServeContent(w, r, path.Base(clean), info.ModTime(), f)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	project, relPath := query.Get("project"), query.Get("path")
	if project == "" || relPath == "" {
		writeMessage(w, r, http.StatusBadRequest, "error.missingProjectOrPath")
		return
	}
	f, info, clean, err := s.ws.OpenPath(project, relPath)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	defer f.Close()
	if !info.Mode().IsRegular() {
		writeMessage(w, r, http.StatusBadRequest, "error.notRegularFile")
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(clean)})
	if disposition == "" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", disposition)
	http.ServeContent(w, r, path.Base(clean), info.ModTime(), f)
}

func (s *Server) handleZip(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	projectID := query.Get("project")
	if projectID == "" {
		writeMessage(w, r, http.StatusBadRequest, "error.missingProject")
		return
	}
	project, err := s.ws.Project(projectID)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	projectRoot, err := s.ws.ProjectFS(projectID)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	defer projectRoot.Close()
	clean, err := safefs.CleanRel(query.Get("path"))
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	f, info, err := projectRoot.Open(clean)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	f.Close()
	if !info.IsDir() && !info.Mode().IsRegular() {
		writeMessage(w, r, http.StatusBadRequest, "error.notRegularFileOrDirectory")
		return
	}
	baseName := project.Name
	if clean != "" {
		baseName = path.Base(clean)
	}
	if baseName == "" || baseName == "." || baseName == string(filepath.Separator) {
		baseName = project.Name
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": baseName + ".zip"})
	if disposition == "" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", disposition)
	w.WriteHeader(http.StatusOK)
	if err := zipstream.Write(r.Context(), w, projectRoot, clean, baseName); err != nil {
		log.Printf("zip %s/%s: %v", projectID, clean, err)
	}
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	q := strings.TrimSpace(query.Get("q"))
	if q == "" {
		writeMessage(w, r, http.StatusBadRequest, "error.missingQuery")
		return
	}
	roots := make([]search.Root, 0)
	defer func() {
		for _, root := range roots {
			if root.FS != nil {
				root.FS.Close()
			}
		}
	}()
	addRoot := func(project workspace.Project) error {
		fsRoot, err := s.ws.ProjectFS(project.ID)
		if err != nil {
			return err
		}
		roots = append(roots, search.Root{ProjectID: project.ID, ProjectName: project.Name, FS: fsRoot})
		return nil
	}
	if projectID := query.Get("project"); projectID != "" {
		project, err := s.ws.Project(projectID)
		if err != nil {
			writeWorkspaceError(w, r, err)
			return
		}
		if err := addRoot(project); err != nil {
			writeWorkspaceError(w, r, err)
			return
		}
	} else {
		projects, err := s.ws.Projects()
		if err != nil {
			writeWorkspaceError(w, r, err)
			return
		}
		for _, project := range projects {
			if err := addRoot(project); err != nil {
				writeWorkspaceError(w, r, err)
				return
			}
		}
	}
	results, truncated := search.Search(r.Context(), roots, q, 200)
	if results == nil {
		results = []search.Result{}
	}
	writeJSON(w, http.StatusOK, struct {
		Results   []search.Result `json:"results"`
		Truncated bool            `json:"truncated"`
	}{Results: results, Truncated: truncated})
}

func (s *Server) handleChanges(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("project")
	if projectID == "" {
		writeMessage(w, r, http.StatusBadRequest, "error.missingProject")
		return
	}
	project, err := s.ws.Project(projectID)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	type fileChangeResponse struct {
		Path     string `json:"path"`
		Status   string `json:"status"`
		Staged   bool   `json:"staged"`
		Unstaged bool   `json:"unstaged"`
	}
	resp := struct {
		Supported bool                 `json:"supported"`
		Branch    string               `json:"branch,omitempty"`
		Files     []fileChangeResponse `json:"files"`
	}{Files: []fileChangeResponse{}}
	if !project.HasGit {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	projectRoot, err := s.ws.ProjectFS(projectID)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	defer projectRoot.Close()
	changes, err := s.git.Status(r.Context(), project.Dir, projectRoot)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp.Supported = true
	resp.Branch = s.git.Branch(r.Context(), project.Dir)
	for _, change := range changes {
		resp.Files = append(resp.Files, fileChangeResponse{
			Path:     change.Path,
			Status:   change.Status,
			Staged:   change.Staged,
			Unstaged: change.Unstaged,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	projectID, relPath := query.Get("project"), query.Get("path")
	if projectID == "" || relPath == "" {
		writeMessage(w, r, http.StatusBadRequest, "error.missingProjectOrPath")
		return
	}
	project, err := s.ws.Project(projectID)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	if !project.HasGit {
		writeMessage(w, r, http.StatusBadRequest, "error.notGitRepository")
		return
	}
	projectRoot, err := s.ws.ProjectFS(projectID)
	if err != nil {
		writeWorkspaceError(w, r, err)
		return
	}
	defer projectRoot.Close()
	changes, err := s.git.Status(r.Context(), project.Dir, projectRoot)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var change *gitview.FileChange
	for i := range changes {
		if changes[i].Path == relPath {
			change = &changes[i]
			break
		}
	}
	if change == nil {
		writeMessage(w, r, http.StatusNotFound, "error.fileNoChanges")
		return
	}
	diff, err := s.git.Diff(r.Context(), project.Dir, *change, projectRoot)
	if err != nil {
		if errors.Is(err, gitview.ErrUnsafePath) {
			writeMessage(w, r, http.StatusBadRequest, "error.unsafePath")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if diff.Hunks == nil {
		diff.Hunks = []gitview.Hunk{}
	}
	writeJSON(w, http.StatusOK, diff)
}

func writeWorkspaceError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, workspace.ErrInvalidPath):
		writeMessage(w, r, http.StatusBadRequest, "error.invalidPath")
	case errors.Is(err, workspace.ErrWrongType):
		writeMessage(w, r, http.StatusBadRequest, "error.wrongFileType")
	case errors.Is(err, fs.ErrNotExist):
		writeMessage(w, r, http.StatusNotFound, "error.notFound")
	default:
		log.Printf("request error: %v", err)
		writeMessage(w, r, http.StatusInternalServerError, "error.internal")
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
