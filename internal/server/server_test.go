package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/asdozzz/unitman-differ/internal/gitview"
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
	h, root := newServerTestHandler(t)
	if err := os.Symlink(".git", filepath.Join(root, "backend", "meta-link")); err != nil {
		t.Fatal(err)
	}
	requests := []struct {
		path string
		q    url.Values
	}{
		{path: "/api/file", q: url.Values{"project": {"backend"}, "path": {"../secret.txt"}}},
		{path: "/api/file", q: url.Values{"project": {"backend"}, "path": {".git/config"}}},
		{path: "/api/files", q: url.Values{"project": {"backend"}, "path": {"../../"}}},
		{path: "/api/file", q: url.Values{"project": {"../backend"}, "path": {"hello.txt"}}},
		{path: "/api/file", q: url.Values{"project": {"backend"}, "path": {"meta-link/config"}}},
		{path: "/api/download", q: url.Values{"project": {"backend"}, "path": {"meta-link/config"}}},
		{path: "/api/zip", q: url.Values{"project": {"backend"}, "path": {"meta-link"}}},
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

func TestErrorMessagesLocalization(t *testing.T) {
	h, _ := newServerTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("default status = %d, want 400", rec.Code)
	}
	var resp struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error != "missing project" {
		t.Fatalf("default error = %q, want English message", resp.Error)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/files", nil)
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9,en;q=0.8")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ru status = %d, want 400", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error != "не указан проект" {
		t.Fatalf("ru error = %q, want Russian message", resp.Error)
	}

	req = httptest.NewRequest(http.MethodGet, queryTarget("/api/file", url.Values{"project": {"backend"}, "path": {"../secret.txt"}}), nil)
	req.Header.Set("Accept-Language", "ru")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ru traversal status = %d, want 400", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error != "недопустимый путь" {
		t.Fatalf("ru traversal error = %q, want Russian message", resp.Error)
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

func TestZipEndpointSkipsGitFile(t *testing.T) {
	h, root := newServerTestHandler(t)
	writeServerTestFile(t, filepath.Join(root, "frontend", ".git"), "gitdir: /outside/private\n")
	writeServerTestFile(t, filepath.Join(root, "frontend", "real.txt"), "real")
	rec := doRequest(t, h, http.MethodGet, queryTarget("/api/zip", url.Values{"project": {"frontend"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("zip status = %d, body = %s", rec.Code, rec.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/.git") || f.Name == ".git" || f.Name == "frontend/.git" {
			t.Fatalf("zip contains regular .git file: %q", f.Name)
		}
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

func serverGitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func TestChangesAPI(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, "backend")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	serverGitCmd(t, projectDir, "init", "-b", "main")
	serverGitCmd(t, projectDir, "config", "user.name", "test")
	serverGitCmd(t, projectDir, "config", "user.email", "test@example.com")
	writeServerTestFile(t, filepath.Join(projectDir, ".gitignore"), "ignored.txt\n")
	writeServerTestFile(t, filepath.Join(projectDir, "a.txt"), "v1\n")
	serverGitCmd(t, projectDir, "add", "-A")
	serverGitCmd(t, projectDir, "commit", "-m", "init")
	writeServerTestFile(t, filepath.Join(projectDir, "a.txt"), "v2\n")
	writeServerTestFile(t, filepath.Join(projectDir, "staged.txt"), "staged\n")
	serverGitCmd(t, projectDir, "add", "staged.txt")
	writeServerTestFile(t, filepath.Join(projectDir, "new.txt"), "new\n")
	writeServerTestFile(t, filepath.Join(projectDir, "ignored.txt"), "ignored\n")
	if err := os.MkdirAll(filepath.Join(root, "frontend"), 0o755); err != nil {
		t.Fatal(err)
	}

	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	h := New(ws)

	rec := doRequest(t, h, http.MethodGet, queryTarget("/api/changes", url.Values{"project": {"backend"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("changes status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var changesResp struct {
		Supported bool   `json:"supported"`
		Branch    string `json:"branch"`
		Files     []struct {
			Path     string `json:"path"`
			Status   string `json:"status"`
			Staged   bool   `json:"staged"`
			Unstaged bool   `json:"unstaged"`
		} `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &changesResp); err != nil {
		t.Fatal(err)
	}
	if !changesResp.Supported || changesResp.Branch != "main" || len(changesResp.Files) != 3 {
		t.Fatalf("changes response = %+v, want supported main with 3 files", changesResp)
	}
	byPath := map[string]int{}
	for i, f := range changesResp.Files {
		byPath[f.Path] = i
	}
	for path, status := range map[string]string{"a.txt": "modified", "new.txt": "untracked", "staged.txt": "added"} {
		idx, ok := byPath[path]
		if !ok {
			t.Errorf("missing change %s in %+v", path, changesResp.Files)
			continue
		}
		if changesResp.Files[idx].Status != status {
			t.Errorf("change %s status = %q, want %q", path, changesResp.Files[idx].Status, status)
		}
	}
	if _, ok := byPath["ignored.txt"]; ok {
		t.Error("ignored.txt must not appear in changes")
	}

	projectsRec := doRequest(t, h, http.MethodGet, "/api/projects")
	var projectsResp struct {
		Projects []struct {
			ID     string `json:"id"`
			Git    bool   `json:"git"`
			Branch string `json:"branch"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(projectsRec.Body.Bytes(), &projectsResp); err != nil {
		t.Fatal(err)
	}
	if len(projectsResp.Projects) != 2 || projectsResp.Projects[0].ID != "backend" || projectsResp.Projects[0].Branch != "main" {
		t.Fatalf("projects = %+v, want backend with branch main", projectsResp.Projects)
	}
	if projectsResp.Projects[1].Branch != "" {
		t.Fatalf("frontend branch = %q, want empty", projectsResp.Projects[1].Branch)
	}

	nonGit := doRequest(t, h, http.MethodGet, queryTarget("/api/changes", url.Values{"project": {"frontend"}}))
	if nonGit.Code != http.StatusOK {
		t.Fatalf("non-git changes status = %d, body = %s", nonGit.Code, nonGit.Body.String())
	}
	var nonGitResp struct {
		Supported bool              `json:"supported"`
		Files     []json.RawMessage `json:"files"`
	}
	if err := json.Unmarshal(nonGit.Body.Bytes(), &nonGitResp); err != nil {
		t.Fatal(err)
	}
	if nonGitResp.Supported || nonGitResp.Files == nil || len(nonGitResp.Files) != 0 || !strings.Contains(nonGit.Body.String(), `"files":[]`) {
		t.Fatalf("non-git changes = %s, want supported=false and empty files array", nonGit.Body.String())
	}

	if rec := doRequest(t, h, http.MethodGet, "/api/changes"); rec.Code != http.StatusBadRequest {
		t.Errorf("missing project status = %d, want 400", rec.Code)
	}
	if rec := doRequest(t, h, http.MethodGet, queryTarget("/api/changes", url.Values{"project": {"missing"}})); rec.Code != http.StatusNotFound {
		t.Errorf("missing project changes status = %d, want 404", rec.Code)
	}
}

func TestChangesAPIBrokenGit(t *testing.T) {
	root := t.TempDir()
	writeServerTestFile(t, filepath.Join(root, "broken", ".git"), "garbage\n")
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	h := New(ws)
	rec := doRequest(t, h, http.MethodGet, queryTarget("/api/changes", url.Values{"project": {"broken"}}))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("broken git changes status = %d, want 500 (body=%s)", rec.Code, rec.Body.String())
	}
	var errResp struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatal(err)
	}
	if errResp.Error == "" {
		t.Fatalf("error response = %s, want non-empty error", rec.Body.String())
	}
}

func newGitServerTestProject(t *testing.T) (http.Handler, string) {
	t.Helper()
	root := t.TempDir()
	projectDir := filepath.Join(root, "backend")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	serverGitCmd(t, projectDir, "init", "-b", "main")
	serverGitCmd(t, projectDir, "config", "user.name", "test")
	serverGitCmd(t, projectDir, "config", "user.email", "test@example.com")
	writeServerTestFile(t, filepath.Join(projectDir, "a.txt"), "line1\n")
	writeServerTestFile(t, filepath.Join(projectDir, "README.md"), "init\n")
	serverGitCmd(t, projectDir, "add", "-A")
	serverGitCmd(t, projectDir, "commit", "-m", "init")
	if err := os.MkdirAll(filepath.Join(root, "frontend"), 0o755); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return New(ws), root
}

func TestDiffAPI(t *testing.T) {
	h, root := newGitServerTestProject(t)
	projectDir := filepath.Join(root, "backend")
	writeServerTestFile(t, filepath.Join(projectDir, "a.txt"), "line2\n")
	writeServerTestFile(t, filepath.Join(projectDir, "new.txt"), "hello\nworld\n")

	decodeDiff := func(t *testing.T, path string) gitview.Diff {
		t.Helper()
		rec := doRequest(t, h, http.MethodGet, queryTarget("/api/diff", url.Values{"project": {"backend"}, "path": {path}}))
		if rec.Code != http.StatusOK {
			t.Fatalf("diff %s status = %d, body = %s", path, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		var diff gitview.Diff
		if err := json.Unmarshal(rec.Body.Bytes(), &diff); err != nil {
			t.Fatal(err)
		}
		return diff
	}

	modified := decodeDiff(t, "a.txt")
	if modified.Status != "modified" || len(modified.Hunks) == 0 {
		t.Fatalf("modified diff = %+v", modified)
	}
	var texts []string
	for _, line := range modified.Hunks[0].Lines {
		texts = append(texts, line.Kind+":"+line.Text)
	}
	joined := strings.Join(texts, "|")
	if !strings.Contains(joined, "del:line1") || !strings.Contains(joined, "add:line2") {
		t.Fatalf("modified diff lines = %s, want del:line1 and add:line2", joined)
	}

	untracked := decodeDiff(t, "new.txt")
	if untracked.Status != "untracked" || len(untracked.Hunks) != 1 || len(untracked.Hunks[0].Lines) != 2 {
		t.Fatalf("untracked diff = %+v", untracked)
	}
	if untracked.Hunks[0].Lines[0].Kind != "add" || untracked.Hunks[0].Lines[1].Text != "world" {
		t.Fatalf("untracked hunk lines = %+v", untracked.Hunks[0].Lines)
	}
}

func TestDiffAPINotChanged(t *testing.T) {
	h, _ := newGitServerTestProject(t)
	if rec := doRequest(t, h, http.MethodGet, queryTarget("/api/diff", url.Values{"project": {"backend"}, "path": {"README.md"}})); rec.Code != http.StatusNotFound {
		t.Errorf("clean file diff status = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, h, http.MethodGet, queryTarget("/api/diff", url.Values{"project": {"backend"}, "path": {"missing.txt"}})); rec.Code != http.StatusNotFound {
		t.Errorf("missing file diff status = %d, want 404", rec.Code)
	}
	if rec := doRequest(t, h, http.MethodGet, queryTarget("/api/diff", url.Values{"project": {"frontend"}, "path": {"a.txt"}})); rec.Code != http.StatusBadRequest {
		t.Errorf("non-git diff status = %d, want 400", rec.Code)
	}
	if rec := doRequest(t, h, http.MethodGet, queryTarget("/api/diff", url.Values{"project": {"missing"}, "path": {"a.txt"}})); rec.Code != http.StatusNotFound {
		t.Errorf("missing project diff status = %d, want 404", rec.Code)
	}
}

func TestDiffAPIMissingParams(t *testing.T) {
	h, _ := newGitServerTestProject(t)
	for _, target := range []string{
		"/api/diff",
		"/api/diff?project=backend",
		"/api/diff?path=a.txt",
	} {
		rec := doRequest(t, h, http.MethodGet, target)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", target, rec.Code)
		}
	}
}

func TestDiffAPIRejectsSymlinks(t *testing.T) {
	h, root := newGitServerTestProject(t)
	projectDir := filepath.Join(root, "backend")
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	writeServerTestFile(t, secret, "API-SECRET-OUTSIDE-WORKSPACE\n")
	if err := os.Symlink(secret, filepath.Join(projectDir, "outside-link.txt")); err != nil {
		t.Fatal(err)
	}

	rec := doRequest(t, h, http.MethodGet, queryTarget("/api/diff", url.Values{
		"project": {"backend"},
		"path":    {"outside-link.txt"},
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("untracked symlink diff status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "API-SECRET") {
		t.Fatal("untracked symlink diff leaked secret")
	}

	unbornDir := filepath.Join(root, "unborn")
	if err := os.MkdirAll(unbornDir, 0o755); err != nil {
		t.Fatal(err)
	}
	serverGitCmd(t, unbornDir, "init", "-b", "main")
	if err := os.Symlink(secret, filepath.Join(unbornDir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	serverGitCmd(t, unbornDir, "add", "link.txt")
	rec = doRequest(t, h, http.MethodGet, queryTarget("/api/diff", url.Values{
		"project": {"unborn"},
		"path":    {"link.txt"},
	}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unborn staged symlink diff status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "API-SECRET") {
		t.Fatal("unborn staged symlink diff leaked secret")
	}
}

func TestStaticUI(t *testing.T) {
	h, _ := newServerTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("GET / Content-Type = %q, want text/html", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("GET / Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("GET / X-Content-Type-Options = %q, want nosniff", got)
	}
	if !strings.Contains(rec.Body.String(), "/static/app.mjs") {
		t.Fatalf("GET / body does not reference /static/app.mjs: %s", rec.Body.String())
	}

	rec = doRequest(t, h, http.MethodGet, "/static/app.mjs")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/app.mjs status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
		t.Fatalf("GET /static/app.mjs Content-Type = %q, want text/javascript", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("GET /static/app.mjs Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("GET /static/app.mjs X-Content-Type-Options = %q, want nosniff", got)
	}
	if rec.Body.Len() == 0 {
		t.Fatal("GET /static/app.mjs returned empty body")
	}

	rec = doRequest(t, h, http.MethodGet, "/static/app.css")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/app.css status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Fatalf("GET /static/app.css Content-Type = %q, want text/css", got)
	}

	for _, target := range []string{"/unknown", "/static/", "/static/..%2fserver.go", "/static/missing.js"} {
		rec := doRequest(t, h, http.MethodGet, target)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 404/400", target, rec.Code)
		}
	}
}

func TestHealthzEndpoint(t *testing.T) {
	h, _ := newServerTestHandler(t)
	rec := doRequest(t, h, http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "ok\n" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "ok\n")
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/plain; charset=utf-8", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func TestHealthzEndpointDoesNotDependOnWorkspace(t *testing.T) {
	h := New(nil)
	rec := doRequest(t, h, http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("status = %d, body = %q; want 200 ok", rec.Code, rec.Body.String())
	}
}
