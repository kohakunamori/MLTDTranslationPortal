package relay

import (
	"crypto/sha256"
	"fmt"
	"math"
	"strings"
)

type Patch struct {
	Text           string `json:"text"`
	LineNumber     any    `json:"lineNumber"`
	Previous       any    `json:"previous"`
	PreviousStatus any    `json:"previousStatus"`
}

func hashSource(n *jsonNode) string {
	source := n.get("ja")
	if source == nil || source.kind != 's' {
		source = n.get("source")
	}
	if source == nil || source.kind != 's' {
		return ""
	}
	sum := sha256.Sum256([]byte(source.str.text()))
	return fmt.Sprintf("%x", sum)
}
func translationKey(n *jsonNode) string {
	if n.get("zh") != nil || n.get("translation") == nil {
		return "zh"
	}
	return "translation"
}
func replaceField(text, key string, value jsString) (string, error) {
	n, err := parseJSON(text)
	if err != nil || n.kind != '{' {
		return "", Fail("invalid_json", "line is not a JSON object")
	}
	var hits []*jsonNode
	for _, p := range n.rawProps {
		if p.key.text() == key {
			hits = append(hits, p.value)
		}
	}
	if len(hits) == 0 {
		return "", failure("field_missing", "field %q is not a top-level key", key)
	}
	if len(hits) > 1 {
		return "", failure("ambiguous_field", "field %q appears %d times at the top level", key, len(hits))
	}
	hit := hits[0]
	if hit.kind != 's' && hit.kind != 'n' {
		kind := map[byte]string{'{': "object", '[': "array", '#': "scalar", 'b': "scalar"}[hit.kind]
		return "", failure("field_not_string", "field %q is a JSON %s, not a string or null", key, kind)
	}
	return text[:hit.start] + value.literal() + text[hit.end:], nil
}
func PatchText(text string, rawBody []byte) (*Patch, error) {
	body, err := parseJSON(string(rawBody))
	if err != nil || body.kind != '{' {
		return nil, Fail("invalid_json", "请求体必须是对象")
	}
	return patchText(text, body)
}
func patchText(text string, body *jsonNode) (*Patch, error) {
	translation := body.get("translation")
	next := jsString{}
	if translation != nil && translation.kind != 'n' {
		if translation.kind != 's' {
			return nil, Fail("invalid_edit", "translation 必须是字符串或 null")
		}
		next = translation.str
	}
	status := body.get("status")
	var statusValue *jsString
	if status != nil && status.kind != 'n' {
		if status.kind != 's' || strings.TrimSpace(status.str.text()) == "" {
			return nil, Fail("invalid_edit", "status 必须是非空字符串")
		}
		value := stringValue(strings.TrimSpace(status.str.text()))
		if value.text() == "not_needed" {
			return nil, Fail("invalid_edit", "not_needed 是本站派生状态，写回上游请用 accepted 或 pending")
		}
		statusValue = &value
	}
	sha := body.get("source_sha256")
	if sha == nil || sha.kind != 's' || !hex64.MatchString(sha.str.text()) {
		return nil, Fail("invalid_edit", "source_sha256 必须是 64 位十六进制")
	}
	wantedHash := strings.ToLower(sha.str.text())
	kind := body.get("kind").jsString().text()
	if kind == "manifest" {
		index := body.get("manifest_index")
		if index == nil || index.kind != '#' || math.Trunc(index.number) != index.number || index.number < 0 || math.IsInf(index.number, 0) {
			return nil, Fail("invalid_edit", "manifest 编辑需要非负整数 manifest_index")
		}
		manifest, err := parseJSON(text)
		if err != nil {
			return nil, Fail("invalid_json", "manifest is not valid JSON")
		}
		if manifest.kind != '{' {
			return nil, Fail("invalid_json", "manifest is not a JSON object")
		}
		slots := manifest.get("slots")
		if slots == nil || slots.kind != '[' {
			return nil, Fail("invalid_json", "manifest has no slots[] array")
		}
		if index.number >= float64(len(slots.array)) {
			return nil, failure("not_found", "manifest slot %s is out of range", numberString(index.number))
		}
		slot := slots.array[int(index.number)]
		if slot.kind != '{' {
			return nil, failure("source_changed", "manifest slot %s is not an object", numberString(index.number))
		}
		if hashSource(slot) != wantedHash {
			return nil, failure("source_changed", "manifest slot %s does not hash to source_sha256", numberString(index.number))
		}
		field := translationKey(slot)
		previous, previousStatus := oldString(slot.get(field)), oldString(slot.get("status"))
		slot.set(field, stringNode(next))
		if statusValue != nil {
			slot.set("status", stringNode(*statusValue))
		}
		return &Patch{manifest.pretty(), nil, previous, previousStatus}, nil
	}
	if kind != "jsonl" {
		return nil, Fail("invalid_edit", "kind 只能是 jsonl 或 manifest")
	}
	item := body.get("item_key")
	if item == nil || item.kind == 'n' || (item.kind == 's' && item.str.text() == "") {
		return nil, Fail("invalid_edit", "jsonl 编辑需要 item_key")
	}
	if (item.kind != 's' && item.kind != '#') || (item.kind == '#' && (math.IsInf(item.number, 0) || math.IsNaN(item.number))) {
		return nil, Fail("invalid_edit", "line.item_key is required")
	}
	identityKey := stringValue("item_key")
	if n := body.get("identity_field"); n != nil && n.kind == 's' && len(n.str) != 0 {
		identityKey = trimJS(n.str)
		if len(identityKey) == 0 {
			return nil, Fail("invalid_edit", "identity_field must be a non-empty string")
		}
	}
	identity := identityKey.text()
	wantedKey := item.jsString()
	wanted := wantedKey.text()
	keyHits, hashHits := []int{}, []int{}
	var matched *jsonNode
	var matchedRaw string
	start, end, lineNumber := 0, 0, 0
	for pos, line := 0, 1; pos < len(text); line++ {
		stop := strings.IndexByte(text[pos:], '\n')
		if stop < 0 {
			stop = len(text)
		} else {
			stop += pos
		}
		raw := text[pos:stop]
		if strings.TrimSpace(raw) != "" {
			row, err := parseJSON(raw)
			if err != nil {
				return nil, failure("invalid_json", "line %d of the JSONL file is not valid JSON", line)
			}
			if row.kind != '{' {
				return nil, failure("invalid_json", "line %d of the JSONL file is not a JSON object", line)
			}
			if id := row.getJS(identityKey); id != nil && equalJS(id.jsString(), wantedKey) {
				keyHits = append(keyHits, line)
				if hashSource(row) == wantedHash {
					hashHits = append(hashHits, line)
					if matched == nil {
						matched = row
						matchedRaw = raw
						start = pos
						end = stop
						lineNumber = line
					}
				}
			}
		}
		pos = stop + 1
	}
	if len(hashHits) == 0 {
		if len(keyHits) > 0 {
			err := failure("source_changed", "the upstream source for %s %s no longer hashes to source_sha256", identity, wanted)
			err.Detail = map[string]any{"item_key": wantedKey, "identity_field": identityKey, "line": keyHits[0], "lines": keyHits}
			return nil, err
		}
		err := failure("not_found", "no JSONL row has %s %s", identity, wanted)
		err.Detail = map[string]any{"item_key": wantedKey, "identity_field": identityKey}
		return nil, err
	}
	if len(hashHits) > 1 {
		err := failure("ambiguous", "%d rows match %s %s and source_sha256", len(hashHits), identity, wanted)
		err.Detail = map[string]any{"item_key": wantedKey, "identity_field": identityKey, "lines": hashHits}
		return nil, err
	}
	field := translationKey(matched)
	previous := oldString(matched.get(field))
	previousStatus := any(nil)
	lineText, err := replaceField(matchedRaw, field, next)
	if err != nil {
		return nil, err
	}
	if statusValue != nil {
		previousStatus = oldString(matched.get("status"))
		lineText, err = replaceField(lineText, "status", *statusValue)
		if err != nil {
			return nil, err
		}
	}
	if matched.get("translation_stage") != nil {
		stage := "human_translated"
		if next.text() == "" && statusValue != nil && statusValue.text() == "untranslated" {
			stage = "untranslated"
		}
		lineText, err = replaceField(lineText, "translation_stage", stringValue(stage))
		if err != nil {
			return nil, err
		}
	}
	return &Patch{text[:start] + lineText + text[end:], lineNumber, previous, previousStatus}, nil
}
