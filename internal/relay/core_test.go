package relay

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestIPv6HTTPServerListener(t *testing.T) {
	c := DefaultConfig()
	c.Host, c.Port = "::1", 0
	s := &Service{Config: c}
	listener, err := net.Listen("tcp", s.HTTPServer().Addr)
	if err != nil {
		t.Fatalf("IPv6 configured listener cannot bind: %v", err)
	}
	defer listener.Close()
	server := s.HTTPServer()
	defer server.Close()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	response, err := http.Get("http://" + listener.Addr().String() + "/unknown")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatal("wrong IPv6 HTTP route status", response.StatusCode)
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != http.ErrServerClosed {
		t.Fatal(err)
	}
}

type gitFixture struct{ root, bare, work string }

func fixtureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid", "GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, raw)
	}
	return strings.TrimSpace(string(raw))
}
func makeGitFixture(t *testing.T) gitFixture {
	t.Helper()
	root := t.TempDir()
	bare := filepath.Join(root, "remote.git")
	seed := filepath.Join(root, "seed")
	work := filepath.Join(root, "work")
	fixtureGit(t, root, "init", "--bare", "--quiet", "--initial-branch=main", bare)
	fixtureGit(t, root, "init", "--quiet", "--initial-branch=main", seed)
	if err := os.MkdirAll(filepath.Join(seed, "lyrics/songs"), 0o755); err != nil {
		t.Fatal(err)
	}
	text := "{\"item_key\":\"1\",\"ja\":\"前\",\"zh\":\"前译\",\"status\":\"accepted\"}\r\n{\"item_key\":\"2\",\"ja\":\"原文\",\"zh\":null,\"status\":\"pending\"}\r\n"
	if err := os.WriteFile(filepath.Join(seed, "lyrics/songs/sample.jsonl"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, seed, "-c", "core.autocrlf=false", "add", ".")
	fixtureGit(t, seed, "commit", "--quiet", "-m", "fixture")
	fixtureGit(t, seed, "remote", "add", "origin", bare)
	fixtureGit(t, seed, "push", "--quiet", "origin", "main")
	fixtureGit(t, root, "-c", "core.autocrlf=false", "clone", "--quiet", bare, work)
	return gitFixture{root, bare, work}
}
func TestRelayGitCommitNoopAndRefusal(t *testing.T) {
	f := makeGitFixture(t)
	c := DefaultConfig()
	result, err := c.CommitEdit(context.Background(), "test/repo", f.work, "", patchBody("原文", map[string]any{"message": "portal: fixture"}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed || len(result.Commit.SHA) != 40 || result.LineNumber != 2 {
		t.Fatalf("%#v", result)
	}
	remote := fixtureGit(t, f.bare, "show", "main:lyrics/songs/sample.jsonl")
	if !strings.Contains(remote, `"zh":"人工修订"`) || !strings.Contains(remote, `"item_key":"1","ja":"前","zh":"前译"`) {
		t.Fatal(remote)
	}
	result, err = c.CommitEdit(context.Background(), "test/repo", f.work, "", patchBody("原文", nil), nil)
	if err != nil || result.Changed || result.Commit != nil {
		t.Fatalf("%#v %v", result, err)
	}
	_, err = c.CommitEdit(context.Background(), "test/repo", f.work, "", patchBody("stale", nil), nil)
	if codeOf(err) != "source_changed" || fixtureGit(t, f.work, "status", "--short") != "" {
		t.Fatalf("%v", err)
	}
}
func TestRelayHTTPGuardsAndDirectoryAliases(t *testing.T) {
	f := makeGitFixture(t)
	author := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local-fixture-token" {
			t.Error("token header missing")
		}
		fmt.Fprint(w, `{"login":"fixture","id":1}`)
	}))
	defer author.Close()
	c := DefaultConfig()
	c.UserURL = author.URL
	c.Repos = map[string]string{"test/repo": f.work, "test/alias": filepath.Join(f.work, ".")}
	service, err := NewService(c)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, token string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(string(body)))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		service.ServeHTTP(rec, req)
		return rec
	}
	checks := []struct {
		method, path, token string
		body                []byte
		status              int
		code                string
	}{
		{"POST", "/api/edit", "", patchBody("原文", nil), 401, "no_token"},
		{"POST", "/api/edit", "local-fixture-token", patchBody("原文", map[string]any{"repo": "other/repo"}), 404, "repo_unknown"},
		{"POST", "/api/edit", "local-fixture-token", patchBody("原文", map[string]any{"path": "secrets/key"}), 403, "path_not_allowed"},
		{"POST", "/api/nope", "", nil, 404, "no_route"},
		{"POST", "/api/edit", "local-fixture-token", []byte("{bad"), 400, "invalid_json"},
	}
	for _, tc := range checks {
		rec := request(tc.method, tc.path, tc.token, tc.body)
		var body map[string]any
		json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != tc.status || body["error"] != tc.code {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	health := request("GET", "/api/health", "", nil)
	if health.Code != 200 || !strings.Contains(health.Body.String(), `"head":`) || health.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(health.Body.String())
	}
	var wg sync.WaitGroup
	requests := [][]byte{patchBody("原文", nil), patchBody("前", map[string]any{"repo": "test/alias", "item_key": "1", "translation": "另一行"})}
	for _, body := range requests {
		wg.Add(1)
		go func(body []byte) {
			defer wg.Done()
			rec := request("POST", "/api/edit", "local-fixture-token", body)
			if rec.Code != 200 {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		}(body)
	}
	wg.Wait()
	remote := fixtureGit(t, f.bare, "show", "main:lyrics/songs/sample.jsonl")
	if !strings.Contains(remote, "人工修订") || !strings.Contains(remote, "另一行") || fixtureGit(t, f.bare, "rev-list", "--count", "main") != "3" {
		t.Fatal(remote)
	}
	if len(service.locks.entries) != 0 {
		t.Fatal("queue leaked")
	}
}
func TestRelayPathSymlinkRefusal(t *testing.T) {
	f := makeGitFixture(t)
	external := filepath.Join(f.root, "outside.jsonl")
	if err := os.WriteFile(external, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(f.work, "lyrics/songs/link.jsonl")
	if err := os.Symlink(external, link); err != nil {
		t.Skipf("host cannot create symlink: %v", err)
	}
	_, err := confinedFile(f.work, "lyrics/songs/link.jsonl")
	if codeOf(err) != "path_not_allowed" {
		t.Fatalf("%v", err)
	}
	raw, _ := os.ReadFile(external)
	if string(raw) != "outside" {
		t.Fatal("outside changed")
	}
}
func TestRelayCredentialsAndLimits(t *testing.T) {
	token := "local-fixture-secret"
	env := gitEnv(token, nil)
	text := strings.Join(env, "\n")
	if strings.Contains(text, "http://"+token) || !strings.Contains(text, "GIT_CONFIG_KEY_0=http.extraheader") {
		t.Fatal("credential environment")
	}
	if BearerToken("bEaReR \t "+token) != token || BearerToken("Bearerish x") != "" {
		t.Fatal("bearer grammar")
	}
	c := DefaultConfig()
	c.MaxBody = 8
	c.Repos = map[string]string{"test/repo": t.TempDir()}
	service, _ := NewService(c)
	req := httptest.NewRequest("POST", "/api/edit", strings.NewReader(strings.Repeat("a", 9)))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	service.ServeHTTP(rec, req)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "invalid_edit") || strings.Contains(rec.Body.String(), token) {
		t.Fatal(rec.Body.String())
	}
	if StatusFor("field_not_string") != 500 || ClassifyGitError("Authentication failed") != "forbidden" {
		t.Fatal("source status/classification changed")
	}
}
