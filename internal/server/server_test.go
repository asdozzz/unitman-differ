package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asdozzz/unitman-differ/internal/search"
	"github.com/asdozzz/unitman-differ/internal/workspace"
)

func writeServerTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newServerTestHandler(t *testing.T) (http.Handler, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "backend", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "frontend"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeServerTestFile(t, filepath.Join(root, "backend", "hello.txt"), "hello\n")
	writeServerTestFile(t, filepath.Join(root, "backend", "bin.dat"), string([]byte{0, 1, 2, 0xff}))
	writeServerTestFile(t, filepath.Join(root, "backend", "big.txt"), strings.Repeat("a", (2<<20)+1))
	writeServerTestFile(t, filepath.Join(root, "backend", "pic.png"), string([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}))
	writeServerTestFile(t, filepath.Join(root, "backend", ".git", "config"), "secret-config")
	writeServerTestFile(t, filepath.Join(root, "secret.txt"), "top-secret")
	writeServerTestFile(t, filepath.Join(root, "backend", "Beta", "b.txt"), "b")
	writeServerTestFile(t, filepath.Join(root, "backend", "alpha", "a.txt"), "a")
	writeServerTestFile(t, filepath.Join(root, "backend", "apple.txt"), "apple")
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return New(ws), root
}

func doRequest(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func queryTarget(path string, values url.Values) string {
	if len(values) == 0 {
		return path
	}
	return path + "?" + values.Encode()
}

func TestProjectsAPI(t *testing.T) {
	h, _ := newServerTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, "/api/projects")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("Content-Type = %q, want JSON", got)
	}
	var resp struct {
		Projects []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Git  bool   `json:"git"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Projects) != 2 {
		t.Fatalf("projects = %+v, want 2", resp.Projects)
	}
	if resp.Projects[0].ID != "backend" || resp.Projects[0].Name != "backend" || !resp.Projects[0].Git {
		t.Fatalf("projects[0] = %+v", resp.Projects[0])
	}
	if resp.Projects[1].ID != "frontend" || resp.Projects[1].Name != "frontend" || resp.Projects[1].Git {
		t.Fatalf("projects[1] = %+v", resp.Projects[1])
	}
}

func TestFilesAPI(t *testing.T) {
	h, _ := newServerTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, queryTarget("/api/files", url.Values{"project": {"backend"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var resp struct {
		Path    string            `json:"path"`
		Entries []workspace.Entry `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Path != "" {
		t.Fatalf("path = %q, want empty", resp.Path)
	}
	var names []string
	for _, entry := range resp.Entries {
		names = append(names, entry.Name)
	}
	want := []string{"alpha", "Beta", "apple.txt", "big.txt", "bin.dat", "hello.txt", "pic.png"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("entries names = %v, want %v", names, want)
	}
	for _, entry := range resp.Entries {
		if entry.Name == ".git" {
			t.Fatal(".git must not be listed")
		}
	}
	rec = doRequest(t, h, http.MethodGet, queryTarget("/api/files", url.Values{"project": {"backend"}, "path": {"alpha"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("subdir status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var subResp struct {
		Path    string            `json:"path"`
		Entries []workspace.Entry `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &subResp); err != nil {
		t.Fatal(err)
	}
	if subResp.Path != "alpha" || len(subResp.Entries) != 1 || subResp.Entries[0].Path != "alpha/a.txt" {
		t.Fatalf("subdir response = %+v", subResp)
	}
}

func TestFileAPIKinds(t *testing.T) {
	h, _ := newServerTestHandler(t)
	tests := []struct {
		name        string
		path        string
		wantKind    string
		wantContent string
		wantMIME    string
	}{
		{name: "text", path: "hello.txt", wantKind: "text", wantContent: "hello\n"},
		{name: "binary", path: "bin.dat", wantKind: "binary"},
		{name: "too large", path: "big.txt", wantKind: "too_large"},
		{name: "image", path: "pic.png", wantKind: "image", wantMIME: "image/png"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, h, http.MethodGet, queryTarget("/api/file", url.Values{"project": {"backend"}, "path": {tt.path}}))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var got workspace.Preview
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Kind != tt.wantKind || got.Content != tt.wantContent || got.MIME != tt.wantMIME {
				t.Fatalf("Preview = %+v, want kind=%q content=%q mime=%q", got, tt.wantKind, tt.wantContent, tt.wantMIME)
			}
		})
	}
}

func TestAPIPathTraversal(t *testing.T) {
	h, _ := newServerTestHandler(t)
	requests := []struct {
		path string
		q    url.Values
	}{
		{path: "/api/file", q: url.Values{"project": {"backend"}, "path": {"../secret.txt"}}},
		{path: "/api/file", q: url.Values{"project": {"backend"}, "path": {".git/config"}}},
		{path: "/api/files", q: url.Values{"project": {"backend"}, "path": {"../../"}}},
		{path: "/api/file", q: url.Values{"project": {"../backend"}, "path": {"hello.txt"}}},
	}
	for _, req := range requests {
		rec := doRequest(t, h, http.MethodGet, queryTarget(req.path, req.q))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s?%s status = %d, want 400 (body=%s)", req.path, req.q.Encode(), rec.Code, rec.Body.String())
		}
		if bytes.Contains(rec.Body.Bytes(), []byte("top-secret")) || bytes.Contains(rec.Body.Bytes(), []byte("secret-config")) {
			t.Errorf("%s?%s leaked secret in body", req.path, req.q.Encode())
		}
	}
}

func TestAPINotFound(t *testing.T) {
	h, _ := newServerTestHandler(t)
	requests := []struct {
		path string
		q    url.Values
	}{
		{path: "/api/files", q: url.Values{"project": {"missing"}}},
		{path: "/api/files", q: url.Values{"project": {"backend"}, "path": {"missing"}}},
		{path: "/api/file", q: url.Values{"project": {"backend"}, "path": {"missing.txt"}}},
	}
	for _, req := range requests {
		rec := doRequest(t, h, http.MethodGet, queryTarget(req.path, req.q))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s?%s status = %d, want 404 (body=%s)", req.path, req.q.Encode(), rec.Code, rec.Body.String())
		}
	}
}

func TestAPIMissingParams(t *testing.T) {
	h, _ := newServerTestHandler(t)
	requests := []string{
		"/api/files",
		"/api/file",
		queryTarget("/api/file", url.Values{"project": {"backend"}}),
		queryTarget("/api/file", url.Values{"path": {"hello.txt"}}),
	}
	for _, target := range requests {
		rec := doRequest(t, h, http.MethodGet, target)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400 (body=%s)", target, rec.Code, rec.Body.String())
		}
	}
}

func TestAPIMethodNotAllowed(t *testing.T) {
	h, _ := newServerTestHandler(t)
	for _, target := range []string{"/api/projects", "/api/files", "/api/file"} {
		rec := doRequest(t, h, http.MethodPost, target)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s status = %d, want 405", target, rec.Code)
		}
	}
}

func TestRawServesRaster(t *testing.T) {
	h, _ := newServerTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, queryTarget("/api/raw", url.Values{"project": {"backend"}, "path": {"pic.png"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	want := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Fatalf("body = %v, want %v", rec.Body.Bytes(), want)
	}
}

func TestRawRejectsNonRaster(t *testing.T) {
	h, root := newServerTestHandler(t)
	writeServerTestFile(t, filepath.Join(root, "backend", "page.html"), "<script>alert(1)</script>")
	writeServerTestFile(t, filepath.Join(root, "backend", "icon.svg"), `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`)
	for _, relPath := range []string{"hello.txt", "page.html", "icon.svg"} {
		rec := doRequest(t, h, http.MethodGet, queryTarget("/api/raw", url.Values{"project": {"backend"}, "path": {relPath}}))
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("raw %s status = %d, want 415 (body=%s)", relPath, rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "alert") || strings.Contains(body, "<svg") || strings.Contains(body, "hello") {
			t.Errorf("raw %s leaked file content: %q", relPath, body)
		}
	}
}

func TestDownloadAttachment(t *testing.T) {
	h, root := newServerTestHandler(t)
	writeServerTestFile(t, filepath.Join(root, "backend", "привет.txt"), "content-привет")
	for _, relPath := range []string{"hello.txt", "привет.txt"} {
		rec := doRequest(t, h, http.MethodGet, queryTarget("/api/download", url.Values{"project": {"backend"}, "path": {relPath}}))
		if rec.Code != http.StatusOK {
			t.Fatalf("download %s status = %d, body = %s", relPath, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("download %s Content-Type = %q, want application/octet-stream", relPath, got)
		}
		cd := rec.Header().Get("Content-Disposition")
		if !strings.HasPrefix(cd, "attachment") {
			t.Errorf("download %s Content-Disposition = %q, want attachment", relPath, cd)
		}
		if relPath == "привет.txt" && !strings.Contains(strings.ToLower(cd), "utf-8''") {
			t.Errorf("download %s Content-Disposition = %q, want RFC 2231 filename", relPath, cd)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("download %s Cache-Control = %q, want no-store", relPath, got)
		}
		want := "hello\n"
		if relPath == "привет.txt" {
			want = "content-привет"
		}
		if rec.Body.String() != want {
			t.Errorf("download %s body = %q, want %q", relPath, rec.Body.String(), want)
		}
	}
}

func TestZipEndpoint(t *testing.T) {
	h, _ := newServerTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, queryTarget("/api/zip", url.Values{"project": {"backend"}, "path": {"alpha"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("Content-Type = %q, want application/zip", got)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "alpha.zip") {
		t.Fatalf("Content-Disposition = %q, want alpha.zip", cd)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if len(names) != 1 || names[0] != "alpha/a.txt" {
		t.Fatalf("zip entries = %v, want [alpha/a.txt]", names)
	}

	rec = doRequest(t, h, http.MethodGet, queryTarget("/api/zip", url.Values{"project": {"backend"}, "path": {"../secret.txt"}}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("traversal zip status = %d, want 400", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "top-secret") {
		t.Fatalf("traversal zip leaked secret: %q", rec.Body.String())
	}
	rec = doRequest(t, h, http.MethodGet, queryTarget("/api/zip", url.Values{"project": {"backend"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("project zip status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), ".git/config") {
		t.Fatal("project zip must not contain .git")
	}
}

func TestSearchAPI(t *testing.T) {
	h, root := newServerTestHandler(t)
	writeServerTestFile(t, filepath.Join(root, "frontend", "hello-front.txt"), "hello from frontend")
	decode := func(t *testing.T, rec *httptest.ResponseRecorder) ([]search.Result, bool) {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		var resp struct {
			Results   []search.Result `json:"results"`
			Truncated bool            `json:"truncated"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.Results, resp.Truncated
	}

	allResults, truncated := decode(t, doRequest(t, h, http.MethodGet, queryTarget("/api/search", url.Values{"q": {"hello"}})))
	if truncated || len(allResults) != 2 {
		t.Fatalf("global search = %d results, truncated=%v, want 2/0", len(allResults), truncated)
	}
	projects := map[string]bool{}
	for _, r := range allResults {
		projects[r.ProjectID] = true
	}
	if !projects["backend"] || !projects["frontend"] {
		t.Fatalf("global search results = %+v, want backend and frontend", allResults)
	}

	projectResults, _ := decode(t, doRequest(t, h, http.MethodGet, queryTarget("/api/search", url.Values{"q": {"hello"}, "project": {"backend"}})))
	if len(projectResults) != 1 || projectResults[0].ProjectID != "backend" || projectResults[0].Path != "hello.txt" {
		t.Fatalf("project search results = %+v, want backend/hello.txt", projectResults)
	}
}

func TestSearchAPIMissingQuery(t *testing.T) {
	h, _ := newServerTestHandler(t)
	for _, target := range []string{"/api/search", "/api/search?q=", "/api/search?q=%20%20"} {
		rec := doRequest(t, h, http.MethodGet, target)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400 (body=%s)", target, rec.Code, rec.Body.String())
		}
	}
}

func TestSearchAPIUnknownProject(t *testing.T) {
	h, _ := newServerTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, queryTarget("/api/search", url.Values{"q": {"hello"}, "project": {"missing"}}))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
}
