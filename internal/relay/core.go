package relay

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var hex64 = regexp.MustCompile("(?i)^[0-9a-f]{64}$")
var authFailure = regexp.MustCompile("(?i)could not read Username|Authentication failed|terminal prompts disabled|returned error: 40[13]")
var DefaultPrefixes = []string{"locales/", "lyrics/", "manifests/"}

type Config struct {
	Host         string
	Port         int
	Branch       string
	AuthorName   string
	AuthorEmail  string
	MaxBody      int64
	GitTimeout   time.Duration
	Repos        map[string]string
	PathPrefixes []string
	Client       *http.Client
	UserURL      string
}

func DefaultConfig() Config {
	return Config{Host: "127.0.0.1", Port: 21330, Branch: "main",
		AuthorName: "MLTD portal relay", AuthorEmail: "noreply@users.noreply.github.com",
		MaxBody: 1024 * 1024, GitTimeout: 60 * time.Second,
		Repos: map[string]string{}, PathPrefixes: append([]string(nil), DefaultPrefixes...),
		Client: &http.Client{Timeout: 10 * time.Second}, UserURL: "https://api.github.com/user"}
}
func ParseRepos(raw string) (map[string]string, error) {
	result := map[string]string{}
	if raw == "" {
		return result, nil
	}
	var input map[string]any
	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		return nil, fmt.Errorf("RELAY_REPOS 不是合法 JSON：%w", err)
	}
	for slug, value := range input {
		dir, ok := value.(string)
		if !ok || strings.TrimSpace(dir) == "" {
			return nil, fmt.Errorf("RELAY_REPOS 里 %s 的目录为空", slug)
		}
		result[slug] = strings.TrimSpace(dir)
	}
	return result, nil
}
func ConfigFromEnv() (Config, error) {
	c := DefaultConfig()
	stringEnv := func(key string, target *string) {
		if value := os.Getenv(key); value != "" {
			*target = value
		}
	}
	stringEnv("RELAY_HOST", &c.Host)
	stringEnv("RELAY_BRANCH", &c.Branch)
	stringEnv("RELAY_AUTHOR_NAME", &c.AuthorName)
	stringEnv("RELAY_AUTHOR_EMAIL", &c.AuthorEmail)
	if value := os.Getenv("RELAY_PORT"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 || n > 65535 {
			return c, fmt.Errorf("RELAY_PORT 必须是合法端口")
		}
		c.Port = n
	}
	if value := os.Getenv("RELAY_MAX_BODY"); value != "" {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n <= 0 {
			return c, fmt.Errorf("RELAY_MAX_BODY 必须是正整数")
		}
		c.MaxBody = n
	}
	if value := os.Getenv("RELAY_GIT_TIMEOUT_MS"); value != "" {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n <= 0 || n > int64((24*time.Hour)/time.Millisecond) {
			return c, fmt.Errorf("RELAY_GIT_TIMEOUT_MS 必须是有效正整数")
		}
		c.GitTimeout = time.Duration(n) * time.Millisecond
	}
	if value := os.Getenv("RELAY_PATH_PREFIXES"); value != "" {
		c.PathPrefixes = nil
		for _, prefix := range strings.Split(value, ",") {
			if prefix = strings.TrimSpace(prefix); prefix != "" {
				c.PathPrefixes = append(c.PathPrefixes, prefix)
			}
		}
	}
	var err error
	c.Repos, err = ParseRepos(os.Getenv("RELAY_REPOS"))
	return c, err
}
func NormalizePath(raw string, prefixes []string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", Fail("invalid_edit", "path 不能为空")
	}
	value := strings.TrimLeft(strings.TrimSpace(raw), "/")
	if strings.Contains(value, "\\") || strings.Contains(value, "..") || strings.ContainsRune(value, 0) {
		return "", Fail("path_not_allowed", "path 里不能有 .. 或反斜杠")
	}
	clean := path.Clean(value)
	for _, prefix := range prefixes {
		if strings.HasPrefix(clean, prefix) {
			return clean, nil
		}
	}
	return "", failure("path_not_allowed", "只允许写入 %s", strings.Join(prefixes, " / "))
}
func ClassifyGitError(text string) string {
	if authFailure.MatchString(text) {
		return "forbidden"
	}
	return "git_failed"
}

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, fmt.Errorf("git output exceeds %d bytes", b.limit)
	}
	return b.Buffer.Write(p)
}
func gitEnv(token string, extra map[string]string) []string {
	values := map[string]string{}
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(key), "GIT_CONFIG_") {
			continue
		}
		values[key] = value
	}
	values["GIT_TERMINAL_PROMPT"] = "0"
	values["GIT_ASKPASS"] = ""
	values["LC_ALL"] = "C"
	if token != "" {
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
		values["GIT_CONFIG_COUNT"] = "1"
		values["GIT_CONFIG_KEY_0"] = "http.extraheader"
		values["GIT_CONFIG_VALUE_0"] = "Authorization: Basic " + basic
	}
	for key, value := range extra {
		values[key] = value
	}
	env := make([]string, 0, len(values))
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	return env
}
func (c Config) RunGit(ctx context.Context, dir string, args []string, token string, extra map[string]string) (string, error) {
	timeout := c.GitTimeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	commandCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	command := exec.CommandContext(commandCtx, "git", args...)
	command.Dir = dir
	command.Env = gitEnv(token, extra)
	command.WaitDelay = time.Second
	stdout, stderr := &boundedBuffer{limit: 64 * 1024 * 1024}, &boundedBuffer{limit: 64 * 1024 * 1024}
	command.Stdout = stdout
	command.Stderr = stderr
	err := command.Run()
	if err != nil {
		if errors.Is(commandCtx.Err(), context.DeadlineExceeded) {
			return "", failure("git_failed", "git %s 操作超时", args[0])
		}
		if ctx.Err() != nil {
			return "", Fail("git_failed", "git 操作已取消")
		}
		if _, ok := err.(*exec.ExitError); !ok {
			return "", failure("git_failed", "git 无法执行：%s", Scrub(err.Error()))
		}
		raw := stderr.String()
		if raw == "" {
			raw = stdout.String()
		}
		raw = strings.ReplaceAll(raw, tokenOrImpossible(token), "<token>")
		code := ClassifyGitError(raw)
		if code == "forbidden" {
			return "", failure(code, "Token 用不了这个仓库（git %s）：%s", args[0], Scrub(raw))
		}
		return "", failure(code, "git %s 失败：%s", args[0], Scrub(raw))
	}
	return strings.TrimSpace(stdout.String()), nil
}
func tokenOrImpossible(token string) string {
	if token == "" {
		return "\x00\x00"
	}
	return token
}

type Author struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (c Config) ResolveAuthor(ctx context.Context, token string) (*Author, error) {
	endpoint := c.UserURL
	if endpoint == "" {
		endpoint = "https://api.github.com/user"
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "mltd-portal-relay")
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, nil
	}
	defer response.Body.Close()
	if response.StatusCode == 401 {
		return nil, Fail("unauthorized", "Token 无效")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, nil
	}
	var data struct {
		Login string   `json:"login"`
		ID    *float64 `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1024*1024)).Decode(&data); err != nil || data.Login == "" {
		return nil, nil
	}
	email := data.Login + "@users.noreply.github.com"
	if data.ID != nil && mathInteger(*data.ID) {
		email = numberString(*data.ID) + "+" + email
	}
	return &Author{data.Login, email}, nil
}
func mathInteger(n float64) bool { return !strings.ContainsAny(numberString(n), ".eINa") }

type Commit struct {
	SHA     string `json:"sha"`
	HTMLURL string `json:"html_url"`
}
type Result struct {
	Changed        bool    `json:"changed"`
	Path           string  `json:"path"`
	LineNumber     any     `json:"lineNumber"`
	Previous       any     `json:"previous"`
	PreviousStatus any     `json:"previousStatus"`
	Commit         *Commit `json:"commit"`
}

func confinedFile(root, relative string) (string, error) {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	resolvedRoot, err = filepath.Abs(resolvedRoot)
	if err != nil {
		return "", err
	}
	full, err := filepath.EvalSymlinks(filepath.Join(resolvedRoot, filepath.FromSlash(relative)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(resolvedRoot, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", Fail("path_not_allowed", "path 的真实位置超出仓库")
	}
	info, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", Fail("path_not_allowed", "path 不是普通文件")
	}
	return full, nil
}
func (c Config) CommitEdit(ctx context.Context, repo, dir, token string, bodyRaw []byte, author *Author) (*Result, error) {
	body, err := parseJSON(string(bodyRaw))
	if err != nil || body.kind != '{' {
		return nil, Fail("invalid_json", "请求体必须是对象")
	}
	rawPath := body.get("path")
	if rawPath == nil || rawPath.kind != 's' {
		return nil, Fail("invalid_edit", "path 不能为空")
	}
	relative, err := NormalizePath(rawPath.str.text(), c.PathPrefixes)
	if err != nil {
		return nil, err
	}
	branch := c.Branch
	if branch == "" {
		branch = "main"
	}
	var lastPushError error
	for attempt := 0; attempt < 2; attempt++ {
		if _, err = c.RunGit(ctx, dir, []string{"fetch", "--quiet", "origin", branch}, token, nil); err != nil {
			return nil, err
		}
		if _, err = c.RunGit(ctx, dir, []string{"reset", "--hard", "--quiet", "origin/" + branch}, "", nil); err != nil {
			return nil, err
		}
		full, err := confinedFile(dir, relative)
		if err != nil {
			var failure *WriteError
			if errors.As(err, &failure) {
				return nil, err
			}
			return nil, failureWithPath("not_found", fmt.Sprintf("读不到 %s：%s", relative, err), relative)
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return nil, failureWithPath("not_found", fmt.Sprintf("读不到 %s：%s", relative, err), relative)
		}
		applied, err := patchText(string(raw), body)
		if err != nil {
			return nil, err
		}
		result := &Result{Path: relative, LineNumber: applied.LineNumber, Previous: applied.Previous, PreviousStatus: applied.PreviousStatus}
		if applied.Text == string(raw) {
			return result, nil
		}
		if err := os.WriteFile(full, []byte(applied.Text), 0o644); err != nil {
			return nil, failure("git_failed", "写入 %s 失败：%s", relative, err)
		}
		if _, err = c.RunGit(ctx, dir, []string{"add", "--", relative}, "", nil); err != nil {
			return nil, err
		}
		changed, err := c.RunGit(ctx, dir, []string{"diff", "--cached", "--name-only"}, "", nil)
		if err != nil {
			return nil, err
		}
		if changed == "" {
			return result, nil
		}
		if author == nil {
			author = &Author{c.AuthorName, c.AuthorEmail}
		}
		message := "portal: 修改 " + relative
		if n := body.get("message"); n != nil && n.kind == 's' && strings.TrimSpace(n.str.text()) != "" {
			message = strings.TrimSpace(n.str.text())
		}
		env := map[string]string{"GIT_AUTHOR_NAME": author.Name, "GIT_AUTHOR_EMAIL": author.Email, "GIT_COMMITTER_NAME": author.Name, "GIT_COMMITTER_EMAIL": author.Email}
		if _, err = c.RunGit(ctx, dir, []string{"commit", "--quiet", "-m", message}, token, env); err != nil {
			return nil, err
		}
		if _, err = c.RunGit(ctx, dir, []string{"push", "--quiet", "origin", "HEAD:refs/heads/" + branch}, token, nil); err != nil {
			lastPushError = err
			continue
		}
		sha, err := c.RunGit(ctx, dir, []string{"rev-parse", "HEAD"}, "", nil)
		if err != nil {
			return nil, err
		}
		result.Changed = true
		result.Commit = &Commit{sha, "https://github.com/" + repo + "/commit/" + sha}
		return result, nil
	}
	return nil, failure("conflict", "上游一直在变，连续两次没推上去：%s", lastPushError)
}
func failureWithPath(code, message, p string) *WriteError {
	return &WriteError{code, message, map[string]any{"path": p}}
}

type mutexEntry struct {
	token chan struct{}
	refs  int
}
type directoryLocks struct {
	mu      sync.Mutex
	entries map[string]*mutexEntry
}

func (l *directoryLocks) lock(ctx context.Context, key string) (func(), error) {
	l.mu.Lock()
	if l.entries == nil {
		l.entries = map[string]*mutexEntry{}
	}
	entry := l.entries[key]
	if entry == nil {
		entry = &mutexEntry{token: make(chan struct{}, 1)}
		entry.token <- struct{}{}
		l.entries[key] = entry
	}
	entry.refs++
	l.mu.Unlock()
	releaseRef := func() {
		l.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(l.entries, key)
		}
		l.mu.Unlock()
	}
	select {
	case <-ctx.Done():
		releaseRef()
		return nil, ctx.Err()
	case <-entry.token:
		return func() { entry.token <- struct{}{}; releaseRef() }, nil
	}
}
