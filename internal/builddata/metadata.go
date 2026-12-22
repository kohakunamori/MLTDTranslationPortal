package builddata

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	itemIdolCodeRE   = regexp.MustCompile(`(?i)[0-9]{3}[a-z]{3}`)
	bundleIdolCodeRE = regexp.MustCompile(`(?i)[0-9]{3}[a-z]{3}`)
	igpBundleRE      = regexp.MustCompile(`(?i)^scrobj_s04([a-z0-9]{3})\.unity3d$`)
	igpIdolCodeRE    = regexp.MustCompile(`(?i)^[0-9]{3}[a-z0-9]{3}$`)
	igpTitleKeyRE    = regexp.MustCompile(`^ld_song_name_[0-9]+$`)
	imageTitleRE     = regexp.MustCompile(`(?i)_(?:title|logo)\b`)
)

var songTypes = map[string]struct{}{
	"All": {}, "Princess": {}, "Fairy": {}, "Angel": {},
}

// NewMetadata loads the reviewed shared facts and retains their declared order.
func NewMetadata() (*Metadata, error) {
	value, err := Facts()
	if err != nil {
		return nil, fmt.Errorf("load shared facts: %w", err)
	}
	if value == nil {
		return nil, fmt.Errorf("shared facts must be a JSON object")
	}
	data := Obj(Clone(value))
	metadata := &Metadata{Data: data}
	if metadata.CategoryRules, err = requiredObject(data, "CATEGORY_RULES"); err != nil {
		return nil, err
	}
	if metadata.CategoryOrder, err = requiredStrings(data, "CATEGORY_ORDER"); err != nil {
		return nil, err
	}
	if metadata.DomainMeta, err = requiredObject(data, "DOMAIN_META"); err != nil {
		return nil, err
	}
	if metadata.DomainOrder, err = requiredStrings(data, "DOMAIN_ORDER"); err != nil {
		return nil, err
	}
	if metadata.DirectoryByCategory, err = requiredObject(data, "EXPORT_DIRECTORY_BY_CATEGORY"); err != nil {
		return nil, err
	}
	if metadata.ImageCategoryRules, err = requiredObject(data, "IMAGE_CATEGORY_RULES"); err != nil {
		return nil, err
	}
	if metadata.ImageCategoryOrder, err = requiredStrings(data, "IMAGE_CATEGORY_ORDER"); err != nil {
		return nil, err
	}
	if metadata.Idols, err = requiredRows(data, "IDOLS"); err != nil {
		return nil, err
	}
	if metadata.Speakers, err = requiredObject(data, "SPEAKERS"); err != nil {
		return nil, err
	}
	metadata.IdolMap = make(map[string]Object, len(metadata.Idols))
	for index, idol := range metadata.Idols {
		code := Str(idol["code"])
		if code == "" {
			return nil, fmt.Errorf("facts IDOLS[%d] has no code", index)
		}
		metadata.IdolMap[code] = idol
	}
	return metadata, nil
}

func requiredObject(data Object, key string) (Object, error) {
	value, exists := data[key]
	if !exists {
		return nil, fmt.Errorf("shared facts is missing %s", key)
	}
	object, ok := value.(map[string]any)
	if !ok || object == nil {
		return nil, fmt.Errorf("shared facts %s must be an object", key)
	}
	return object, nil
}

func requiredRows(data Object, key string) ([]Object, error) {
	value, exists := data[key]
	if !exists {
		return nil, fmt.Errorf("shared facts is missing %s", key)
	}
	values, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("shared facts %s must be an array", key)
	}
	rows := make([]Object, len(values))
	for index, value := range values {
		row, ok := value.(map[string]any)
		if !ok || row == nil {
			return nil, fmt.Errorf("shared facts %s[%d] must be an object", key, index)
		}
		rows[index] = row
	}
	return rows, nil
}

func requiredStrings(data Object, key string) ([]string, error) {
	value, exists := data[key]
	if !exists {
		return nil, fmt.Errorf("shared facts is missing %s", key)
	}
	values, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("shared facts %s must be an array", key)
	}
	result := make([]string, len(values))
	for index, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("shared facts %s[%d] must be a string", key, index)
		}
		result[index] = text
	}
	return result, nil
}

// CategoryID preserves the frontend taxonomy's first-match rules.
func (m *Metadata) CategoryID(bundle, itemKey string) string {
	b := strings.ToLower(bundle)
	k := strings.ToLower(itemKey)
	switch {
	case strings.HasPrefix(b, "scrobj_") || strings.Contains(b, "lyric"):
		return "lyrics"
	case strings.HasPrefix(b, "event_") && (strings.Contains(b, "chat") || strings.Contains(k, "chat")):
		return "event_chat"
	case strings.HasPrefix(b, "event_") || (strings.Contains(b, "story") && !strings.HasPrefix(b, "special_")):
		return "event_story"
	case strings.HasPrefix(b, "special_"):
		return "special_commu"
	case b == "st_jp.gtx" || strings.HasPrefix(b, "st_"):
		return "main_commu"
	case strings.HasPrefix(b, "card_episode_"):
		return "card_episode"
	case strings.HasPrefix(b, "card_blst_"):
		return "card_blog"
	case b == "cd_jp.gtx" || strings.HasPrefix(b, "cd_"):
		return "card_skill"
	case b == "cm_jp.gtx" || strings.HasPrefix(b, "cm_"):
		return "theater_comm"
	case b == "mb_jp.gtx" || strings.HasPrefix(b, "mb_"):
		return "message_board"
	case strings.HasPrefix(b, "liveresult_"):
		return "live_result"
	case strings.HasPrefix(b, "lbonus_"):
		return "login_bonus"
	case strings.HasPrefix(b, "birth_bdl"):
		return "birth_live"
	case strings.HasPrefix(b, "birth_ent") || strings.HasPrefix(b, "birth_"):
		return "birth_greet"
	default:
		return "system_ui"
	}
}

// DetectIdol follows item-key identity, then speaker identity, then bundle identity.
func (m *Metadata) DetectIdol(bundle, itemKey, source string) Object {
	_ = source
	if m == nil {
		return nil
	}
	if itemKey != "" {
		for _, location := range itemIdolCodeRE.FindAllStringIndex(itemKey, -1) {
			if !itemCodeBoundary(itemKey, location[0], location[1]) {
				continue
			}
			code := strings.ToLower(itemKey[location[0]:location[1]])
			if idol, ok := m.IdolMap[code]; ok {
				return Obj(Clone(idol))
			}
			break
		}
		for _, code := range sortedObjectKeys(m.Speakers) {
			if !strings.Contains(itemKey, code) {
				continue
			}
			if idol, ok := m.IdolMap[code]; ok {
				return Obj(Clone(idol))
			}
			speaker := Obj(m.Speakers[code])
			return Object{
				"code":    code,
				"id":      0,
				"name_ja": Str(speaker["name_ja"]),
				"name_zh": Str(speaker["name_zh"]),
				"type":    "Guest",
				"color":   "#666666",
			}
		}
	}
	if bundle != "" {
		match := bundleIdolCodeRE.FindString(bundle)
		if match != "" {
			if idol, ok := m.IdolMap[strings.ToLower(match)]; ok {
				return Obj(Clone(idol))
			}
		}
	}
	return nil
}

func itemCodeBoundary(text string, start, end int) bool {
	before := start == 0 || text[start-1] == '_' || isASCIILetter(text[start-1])
	after := end == len(text) || text[end] == '_' || isASCIIDigit(text[end]) || isASCIILetter(text[end])
	return before && after
}

func isASCIILower(value byte) bool { return value >= 'a' && value <= 'z' }
func isASCIILetter(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}
func isASCIIDigit(value byte) bool { return value >= '0' && value <= '9' }

// UpstreamPathForBundle returns the one canonical writable JSONL path, if any.
func (m *Metadata) UpstreamPathForBundle(bundle, itemKey string) string {
	name := trimJSWhitespace(bundle)
	if name == "" || m == nil {
		return ""
	}
	base := metadataStripSuffix(name, ".unity3d")
	if base == "" || strings.ContainsAny(base, `/\`) {
		return ""
	}
	category := m.CategoryID(name, itemKey)
	if category == "lyrics" {
		return "lyrics/songs/" + base + ".jsonl"
	}
	directory := Str(m.DirectoryByCategory[category])
	if directory == "" {
		return ""
	}
	return "locales/" + directory + "/" + base + ".jsonl"
}

// DetectImageCategory preserves the manifest-name precedence used by the Node generator.
func (m *Metadata) DetectImageCategory(bundle string) string {
	b := strings.ToLower(bundle)
	switch {
	case strings.HasPrefix(b, "ex4c"):
		return "comic"
	case strings.HasPrefix(b, "exwb"):
		return "whiteboard"
	case strings.HasPrefix(b, "hitokoma"):
		return "hitokoma"
	case strings.Contains(b, "stamp"):
		return "stamp"
	case strings.HasPrefix(b, "title") || imageTitleRE.MatchString(b):
		return "title"
	case strings.Contains(b, "tutorial") || strings.HasPrefix(b, "specialeventinfo"):
		return "tutorial"
	case strings.HasPrefix(b, "costume") || strings.Contains(b, "salesinfo"):
		return "costume"
	case strings.HasPrefix(b, "event"):
		return "event"
	default:
		return ""
	}
}

// NewSongResolver merges captured facts over reviewed masters and validates every
// declared variant before returning the resolver. A nil details object loads the
// bundled song-variants.json, matching the Node generator's default resolver.
func (m *Metadata) NewSongResolver(details Object) (SongResolver, error) {
	if m == nil {
		return nil, fmt.Errorf("metadata is nil")
	}
	if details == nil {
		value, err := SharedJSON("song-variants.json")
		if err != nil {
			return nil, fmt.Errorf("load shared song variants: %w", err)
		}
		var ok bool
		details, ok = value.(map[string]any)
		if !ok || details == nil {
			return nil, fmt.Errorf("shared song variants must be a JSON object")
		}
	}

	masters := Object{}
	for key, value := range Obj(m.Data["SONG_MASTER_EXTRA"]) {
		masters[key] = Clone(value)
	}
	for key, value := range Obj(m.Data["SONG_MASTER"]) {
		masters[key] = Clone(value)
	}
	songs := Object{}
	for key, value := range masters {
		songs[key] = Obj(Clone(value))
	}

	capturedSongs, ok := details["songs"].(map[string]any)
	if details["songs"] != nil && !ok {
		return nil, fmt.Errorf("song details songs must be an object")
	}
	for code, value := range capturedSongs {
		captured := Obj(value)
		name, ok := captured["name_ja"].(string)
		if !ok || trimJSWhitespace(name) == "" {
			return nil, fmt.Errorf("song details missing a formal title for %s", code)
		}
		song := Obj(Clone(songs[code]))
		song["bundle"] = "scrobj_" + code + ".unity3d"
		song["name_ja"] = name
		if id, ok := integerValue(captured["mst_song_id"]); ok && id > 0 {
			song["mst_song_id"] = id
		}
		if songType, ok := captured["type"].(string); ok {
			if _, allowed := songTypes[songType]; allowed {
				song["type"] = songType
			}
		}
		songs[code] = song
	}

	rawVariants, hasVariants := details["variants"]
	if hasVariants && rawVariants != nil {
		if _, ok := rawVariants.(map[string]any); !ok {
			return nil, fmt.Errorf("song details variants must be an object")
		}
	}
	variants := Object{}
	for key, value := range Obj(rawVariants) {
		parent, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("song variant relationship is invalid: %s", key)
		}
		variants[key] = parent
	}
	for key, value := range Obj(m.Data["SONG_VARIANT_OVERRIDES"]) {
		parent, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("built-in song variant relationship is invalid: %s", key)
		}
		variants[key] = parent
	}
	for code, raw := range variants {
		parent := Str(raw)
		if code == parent {
			return nil, fmt.Errorf("song variant relationship is invalid: %s -> %s", code, parent)
		}
		if _, exists := songs[parent]; !exists {
			return nil, fmt.Errorf("song variant relationship is invalid: %s -> %s", code, parent)
		}
	}

	capturedSingers, ok := details["default_singers"].(map[string]any)
	if details["default_singers"] != nil && !ok {
		return nil, fmt.Errorf("song details default_singers must be an object")
	}
	for code, value := range capturedSingers {
		if value == nil {
			continue
		}
		if _, ok := value.([]any); !ok {
			return nil, fmt.Errorf("song details default_singers for %s must be an array", code)
		}
	}
	for code, rawSong := range songs {
		value := Obj(rawSong)["default_singer_ids"]
		if value == nil {
			continue
		}
		if _, ok := value.([]any); !ok {
			return nil, fmt.Errorf("song master default_singer_ids for %s must be an array", code)
		}
	}
	idolsByID := make(map[int]Object)
	for _, idol := range m.Idols {
		idolsByID[Int(idol["id"])] = idol
	}
	for code, raw := range m.Speakers {
		if !regexp.MustCompile(`^20[0-9]`).MatchString(code) {
			continue
		}
		speaker := Obj(raw)
		idolsByID[Int(code[:3])] = Object{
			"id":      Int(code[:3]),
			"code":    code,
			"name_ja": Str(speaker["name_ja"]),
			"name_zh": Str(speaker["name_zh"]),
			"type":    "Guest",
			"color":   "#0f766e",
		}
	}

	return func(bundle string) Object {
		code := metadataStripPrefix(bundle, "scrobj_")
		code = metadataStripSuffix(code, ".unity3d")
		code = strings.ToLower(code)
		direct, directExists := songs[code]
		parent := Str(variants[code])
		song := direct
		if !directExists {
			song = songs[parent]
		}
		if song == nil {
			return nil
		}
		result := Obj(Clone(song))
		if directExists {
			result["variant_of"] = nil
			result["canonical_key"] = code
		} else {
			result["variant_of"] = parent
			result["canonical_key"] = parent
		}

		var rawSingers any
		if value, exists := capturedSingers[code]; exists && value != nil {
			rawSingers = value
		} else if master, exists := songs[code]; exists && master != nil {
			rawSingers = Obj(master)["default_singer_ids"]
		}
		singerValues := Arr(rawSingers)
		singerIDs := append([]any(nil), singerValues...)
		singers := make([]any, 0, len(singerValues))
		for _, value := range singerValues {
			id, ok := integerValue(value)
			if !ok {
				continue
			}
			idol := idolsByID[int(id)]
			if idol == nil {
				continue
			}
			singers = append(singers, Obj(Clone(idol)))
		}
		result["default_singer_ids"] = singerIDs
		result["default_singers"] = singers
		return result
	}, nil
}

func integerValue(value any) (int64, bool) {
	switch number := value.(type) {
	case json.Number:
		parsed, err := strconv.ParseFloat(string(number), 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || math.Trunc(parsed) != parsed {
			return 0, false
		}
		return int64(parsed), true
	case int:
		return int64(number), true
	case int64:
		return number, true
	case float64:
		if math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number {
			return 0, false
		}
		return int64(number), true
	default:
		return 0, false
	}
}

// RecoverIgpSongTitles accepts only one source title per matching iGP bundle and
// only when that normalized title is present in the matching solo lyrics.
func (m *Metadata) RecoverIgpSongTitles(rows map[string][]Object, known SongResolver) map[string]Object {
	compact := make(map[string][]sourceRow, len(rows))
	for name, group := range rows {
		values := make([]sourceRow, len(group))
		for index, row := range group {
			values[index] = packSourceRow(row)
		}
		compact[name] = values
	}
	return m.recoverIgpSongTitles(compact, known)
}

func (m *Metadata) recoverIgpSongTitles(rows map[string][]sourceRow, known SongResolver) map[string]Object {
	recovered := make(map[string]Object)
	if m == nil {
		return recovered
	}
	for bundle, lyrics := range rows {
		match := igpBundleRE.FindStringSubmatch(bundle)
		if match == nil || known != nil && known(bundle) != nil {
			continue
		}
		suffix := strings.ToLower(match[1])
		var matchingCode string
		matches := 0
		for _, idol := range m.Idols {
			code := Str(idol["code"])
			if !igpIdolCodeRE.MatchString(code) || !strings.EqualFold(code[3:], suffix) {
				continue
			}
			matchingCode = code
			matches++
		}
		if matches != 1 {
			continue
		}
		sourceBundle := "igp_" + matchingCode + "_jp.gtx"
		type candidate struct {
			title   string
			itemKey string
		}
		candidates := make(map[string]candidate)
		for _, row := range rows[sourceBundle] {
			itemKey := Str(row.get("item_key"))
			if !igpTitleKeyRE.MatchString(itemKey) {
				continue
			}
			title := trimJSWhitespace(Str(row.get("source")))
			key := normalizeIgpTitle(title)
			if key == "" {
				continue
			}
			if _, exists := candidates[key]; !exists {
				candidates[key] = candidate{title: title, itemKey: itemKey}
			}
		}
		if len(candidates) != 1 {
			continue
		}
		var normalizedTitle string
		var selected candidate
		for key, value := range candidates {
			normalizedTitle, selected = key, value
		}
		if len([]rune(normalizedTitle)) < 6 {
			continue
		}
		matchedLyrics := false
		for _, row := range lyrics {
			if Str(row.get("category")) == "lyrics" &&
				strings.Contains(normalizeIgpTitle(Str(row.get("source"))), normalizedTitle) {
				matchedLyrics = true
				break
			}
		}
		if !matchedLyrics {
			continue
		}
		recovered[bundle] = Object{
			"name_ja":            selected.title,
			"name_zh":            "",
			"type":               nil,
			"mst_song_id":        0,
			"canonical_key":      "s04" + suffix,
			"variant_of":         nil,
			"default_singer_ids": []any{},
			"default_singers":    []any{},
			"title_source": Object{
				"kind":     "igp_lyric_match",
				"bundle":   sourceBundle,
				"item_key": selected.itemKey,
			},
		}
	}
	return recovered
}

func normalizeIgpTitle(value string) string {
	normalized := norm.NFKC.String(value)
	var output strings.Builder
	for _, char := range normalized {
		if isJSWhitespace(char) {
			continue
		}
		output.WriteRune(char)
	}
	return output.String()
}

func metadataStripPrefix(value, prefix string) string {
	if len(value) >= len(prefix) && strings.EqualFold(value[:len(prefix)], prefix) {
		return value[len(prefix):]
	}
	return value
}

func metadataStripSuffix(value, suffix string) string {
	if len(value) >= len(suffix) && strings.EqualFold(value[len(value)-len(suffix):], suffix) {
		return value[:len(value)-len(suffix)]
	}
	return value
}

func sortedObjectKeys(object Object) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func isJSWhitespace(char rune) bool {
	switch char {
	case '\t', '\n', '\v', '\f', '\r', ' ', '\u00a0', '\u2028', '\u2029', '\ufeff':
		return true
	default:
		return unicode.Is(unicode.Zs, char)
	}
}

func trimJSWhitespace(value string) string {
	chars := []rune(value)
	start, end := 0, len(chars)
	for start < end && isJSWhitespace(chars[start]) {
		start++
	}
	for end > start && isJSWhitespace(chars[end-1]) {
		end--
	}
	return string(chars[start:end])
}
