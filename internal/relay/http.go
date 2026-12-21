package relay

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	Config Config
	locks  directoryLocks
}

func NewService(c Config) (*Service, error) {
	if len(c.Repos) == 0 {
		return nil, fmt.Errorf("RELAY_REPOS 没有配置任何仓库，拒绝启动")
	}
	return &Service{Config: c}, nil
}
func (s *Service) HTTPServer() *http.Server {
	return &http.Server{Addr: net.JoinHostPort(s.Config.Host, strconv.Itoa(s.Config.Port)), Handler: s, ReadTimeout: 60 * time.Second, ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 5 * time.Second}
}
func sendJSON(w http.ResponseWriter, status int, payload any) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		http.Error(w, "invalid response", 500)
		return
	}
	raw := bytes.TrimSuffix(out.Bytes(), []byte{'\n'})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
func BearerToken(header string) string {
	if len(header) < 7 || !strings.EqualFold(header[:6], "bearer") || !strings.ContainsRune(" \t\r\n\v\f", rune(header[6])) {
		return ""
	}
	return strings.TrimSpace(header[7:])
}
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/api/health" {
		repos := map[string]any{}
		for slug, dir := range s.Config.Repos {
			head, err := s.Config.RunGit(r.Context(), dir, []string{"rev-parse", "--short", "HEAD"}, "", nil)
			message := ""
			if err != nil {
				message = Scrub(err.Error())
			}
			repos[slug] = map[string]string{"dir": dir, "head": head, "error": message}
		}
		sendJSON(w, 200, map[string]any{"ok": true, "branch": s.Config.Branch, "path_prefixes": s.Config.PathPrefixes, "repos": repos})
		return
	}
	if r.Method != "POST" || r.URL.Path != "/api/edit" {
		sendJSON(w, 404, map[string]any{"error": "no_route", "message": "只有 POST /api/edit 与 GET /api/health"})
		return
	}
	result, err := s.handleEdit(w, r)
	if err == nil {
		sendJSON(w, 200, result)
		return
	}
	var failure *WriteError
	if !errors.As(err, &failure) {
		failure = Fail("unexpected", err.Error())
	}
	message := strings.ReplaceAll(failure.Message, tokenOrImpossible(BearerToken(r.Header.Get("Authorization"))), "<token>")
	payload := map[string]any{"error": failure.Code, "message": Scrub(message)}
	if p, ok := failure.Detail["path"]; ok {
		payload["path"] = p
	}
	sendJSON(w, StatusFor(failure.Code), payload)
}
func (s *Service) handleEdit(w http.ResponseWriter, r *http.Request) (*Result, error) {
	token := BearerToken(r.Header.Get("Authorization"))
	if token == "" {
		return nil, Fail("no_token", "缺少 Token（Authorization: Bearer）")
	}
	limit := s.Config.MaxBody
	if limit <= 0 {
		limit = 1024 * 1024
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		return nil, failure("invalid_edit", "请求体超过 %d 字节或无法读取", limit)
	}
	body, err := parseJSON(string(raw))
	if err != nil {
		return nil, failure("invalid_json", "请求体不是合法 JSON：%s", err)
	}
	if body.kind != '{' {
		return nil, Fail("invalid_json", "请求体必须是对象")
	}
	repo := ""
	if n := body.get("repo"); n != nil && n.kind == 's' {
		repo = n.str.text()
	}
	dir, ok := s.Config.Repos[repo]
	if !ok || dir == "" {
		label := repo
		if label == "" {
			label = "(空)"
		}
		return nil, failure("repo_unknown", "不管理仓库 %s", label)
	}
	p := body.get("path")
	if p == nil || p.kind != 's' {
		return nil, Fail("invalid_edit", "path 不能为空")
	}
	if _, err := NormalizePath(p.str.text(), s.Config.PathPrefixes); err != nil {
		return nil, err
	}
	key, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, failure("git_failed", "读不到仓库：%s", err)
	}
	key, err = filepath.Abs(key)
	if err != nil {
		return nil, err
	}
	author, err := s.Config.ResolveAuthor(r.Context(), token)
	if err != nil {
		return nil, err
	}
	unlock, err := s.locks.lock(r.Context(), key)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return s.Config.CommitEdit(r.Context(), repo, dir, token, raw, author)
}
