package builddata

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const defaultMaxRowsPerPage = 2000

var (
	repoSpecPattern        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	portalCommitPattern    = regexp.MustCompile(`(?i)^[0-9a-f]{7,40}$`)
	httpImageBasePattern   = regexp.MustCompile(`^https?://\S+$`)
	assetVersionPattern    = regexp.MustCompile(`^[0-9]+$`)
	leadingHorizontalSpace = regexp.MustCompile(`\s`)
)

// BuildError marks deterministic input and source-contract failures.
type BuildError struct {
	Message string
}

func (e *BuildError) Error() string { return e.Message }

func buildErrorf(format string, args ...any) error {
	return &BuildError{Message: fmt.Sprintf(format, args...)}
}

// ValidateSettings performs the same pre-ingest option checks as the source
// generator. Build applies defaults before calling this function.
func ValidateSettings(settings Settings) error {
	for _, field := range []struct {
		name  string
		value string
		flag  string
	}{
		{name: "assetsRepo", value: settings.AssetsRepo, flag: "assets-repo"},
		{name: "clientRepo", value: settings.ClientRepo, flag: "client-repo"},
	} {
		if !repoSpecPattern.MatchString(field.value) {
			return buildErrorf("--%s 必须是 owner/name 形状，收到 %q", field.flag, field.value)
		}
	}
	if settings.Ref == "" || leadingHorizontalSpace.MatchString(settings.Ref) ||
		strings.Contains(settings.Ref, "..") || strings.HasPrefix(settings.Ref, "-") {
		return buildErrorf("--ref 不是合法的分支名：%q", settings.Ref)
	}
	if settings.ImageBase != "" && !httpImageBasePattern.MatchString(settings.ImageBase) {
		return buildErrorf("--image-base 必须留空或 http(s) 地址，收到 %q", settings.ImageBase)
	}
	portalCommit := strings.TrimSpace(settings.PortalCommit)
	if portalCommit != "" && !portalCommitPattern.MatchString(portalCommit) {
		return buildErrorf("--portal-commit 必须是 git 提交 sha，收到 %q", settings.PortalCommit)
	}
	if settings.GeneratedAt != "" {
		if err := validateISOStamp(settings.GeneratedAt); err != nil {
			return buildErrorf("--generated-at 必须是 ISO-8601 时间戳，收到 %q", settings.GeneratedAt)
		}
	}
	if strings.TrimSpace(settings.Out) == "" {
		return buildErrorf("--out 不能为空")
	}
	if settings.MaxRowsPerPage != "" {
		value, err := strconv.ParseFloat(strings.TrimSpace(settings.MaxRowsPerPage), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value || value < 1 {
			return buildErrorf("--max-rows-per-page 必须是正整数，收到 %q", settings.MaxRowsPerPage)
		}
	}
	return nil
}

func validateISOStamp(value string) error {
	if !strings.Contains(value, "T") {
		return fmt.Errorf("missing time separator")
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
	} {
		if _, err := time.Parse(layout, value); err == nil {
			return nil
		}
	}
	return fmt.Errorf("invalid ISO-8601 timestamp")
}

func effectiveMaxRows(settings Settings) int {
	if strings.TrimSpace(settings.MaxRowsPerPage) == "" {
		return defaultMaxRowsPerPage
	}
	return int(Num(settings.MaxRowsPerPage))
}

func rowStatus(raw Object, translation any) string {
	status := strings.ToLower(Str(raw["status"]))
	text, ok := translation.(string)
	hasText := ok && text != ""
	if !hasText {
		return "untranslated"
	}
	switch status {
	case "accepted":
		return "accepted"
	case "pending", "needs_review":
		return "pending"
	default:
		return "untranslated"
	}
}

func sourceNeedsTranslation(source any) bool {
	text := Str(source)
	for _, r := range text {
		if (r >= 0x3040 && r <= 0x30ff) ||
			(r >= 0x3400 && r <= 0x4dbf) ||
			(r >= 0x4e00 && r <= 0x9fff) ||
			r == '\u3005' || r == '\u3006' {
			return true
		}
		if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
			return true
		}
	}
	return false
}

func displayStatus(raw Object, translation any) string {
	status := rowStatus(raw, translation)
	source := raw["ja"]
	if source == nil {
		source = raw["source"]
	}
	if status == "untranslated" && !sourceNeedsTranslation(source) {
		return "not_needed"
	}
	return status
}

func bundleFileBase(bundle string) string {
	value := stripSuffixFold(bundle, ".unity3d")
	value = stripSuffixFold(value, ".json")
	var out strings.Builder
	for _, r := range value {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') ||
			(r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			out.WriteRune(r)
			continue
		}
		out.WriteByte('_')
	}
	return out.String()
}

func progressOf(translated, translatable int) float64 {
	if translatable <= 0 {
		return 0
	}
	return math.Round((float64(translated)/float64(translatable))*10000) / 100
}

func assetVersionOf(raw Object) (string, error) {
	declared := strings.TrimSpace(Str(raw["asset_version"]))
	legacy := strings.TrimSpace(Str(raw["base_version"]))
	value := declared
	if value == "" {
		value = legacy
	}
	if value == "" {
		return "", nil
	}
	if !assetVersionPattern.MatchString(value) {
		return "", buildErrorf("非法资产版本轴 %q：只接受纯数字，复合版本 9.0.200+1077100 会被拒绝", value)
	}
	return value, nil
}

func stripSuffixFold(value, suffix string) string {
	if len(value) >= len(suffix) && strings.EqualFold(value[len(value)-len(suffix):], suffix) {
		return value[:len(value)-len(suffix)]
	}
	return value
}
