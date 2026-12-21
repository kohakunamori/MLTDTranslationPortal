package relay

import (
	"fmt"
	"regexp"
	"strings"
)

type WriteError struct {
	Code    string
	Message string
	Detail  map[string]any
}

func (e *WriteError) Error() string         { return e.Message }
func Fail(code, message string) *WriteError { return &WriteError{Code: code, Message: message} }
func failure(code, format string, args ...any) *WriteError {
	return Fail(code, fmt.Sprintf(format, args...))
}
func StatusFor(code string) int {
	switch code {
	case "no_token", "unauthorized":
		return 401
	case "forbidden", "path_not_allowed":
		return 403
	case "not_found", "repo_unknown":
		return 404
	case "invalid_edit", "invalid_json", "field_missing":
		return 400
	case "ambiguous", "source_changed", "conflict":
		return 409
	case "not_modified":
		return 200
	case "git_failed":
		return 502
	default:
		return 500
	}
}

var credentialURL = regexp.MustCompile("https?://[^\\s@/]+:[^\\s@/]+@")
var tokenPattern = regexp.MustCompile("\\b(gh[pousr]_[A-Za-z0-9]{10,}|github_pat_[A-Za-z0-9_]{10,})\\b")
var basicPattern = regexp.MustCompile("Authorization: Basic \\S+")

func Scrub(text string) string {
	text = credentialURL.ReplaceAllString(text, "https://")
	text = tokenPattern.ReplaceAllString(text, "<token>")
	text = basicPattern.ReplaceAllString(text, "Authorization: Basic <token>")
	return strings.TrimSpace(text)
}
