package relay

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func patchBody(source string, overrides map[string]any) []byte {
	sum := sha256.Sum256([]byte(source))
	body := map[string]any{"kind": "jsonl", "path": "lyrics/songs/sample.jsonl", "repo": "test/repo", "item_key": "2", "source_sha256": fmt.Sprintf("%x", sum), "translation": "人工修订", "status": "accepted"}
	for k, v := range overrides {
		body[k] = v
	}
	raw, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	return raw
}
func codeOf(err error) string {
	var failure *WriteError
	if errors.As(err, &failure) {
		return failure.Code
	}
	return ""
}
func TestPatchPreservesJSONLBytesAndStages(t *testing.T) {
	text := "{ \"item_key\": \"1\", \"ja\": \"前\", \"zh\": \"before\", \"status\": \"accepted\" }\r\n" +
		"  {\"item_key\":\"2\",\"ja\":\"原文\",\"zh\":null,\"status\":\"pending\",\"translation_stage\":\"llm_translated\",\"nested\":{\"zh\":\"untouched\"},\"escaped\":\"\\u4e2d\"}\r\n" +
		"{\"item_key\":\"3\",\"ja\":\"後\",\"translation\":\"after\"}\r\n"
	patch, err := PatchText(text, patchBody("原文", nil))
	if err != nil {
		t.Fatal(err)
	}
	before, after := strings.Split(text, "\n"), strings.Split(patch.Text, "\n")
	if before[0] != after[0] || before[2] != after[2] || !strings.HasSuffix(after[1], "\r") {
		t.Fatal("unrelated bytes or CRLF changed")
	}
	if patch.LineNumber != 2 || patch.Previous != nil || fmt.Sprint(patch.PreviousStatus) != "pending" {
		t.Fatalf("metadata %#v", patch)
	}
	if !strings.Contains(after[1], `"nested":{"zh":"untouched"},"escaped":"\u4e2d"`) {
		t.Fatal(after[1])
	}
	if !strings.Contains(after[1], `"translation_stage":"human_translated"`) {
		t.Fatal(after[1])
	}
	reset, err := PatchText(patch.Text, patchBody("原文", map[string]any{"translation": "", "status": "untranslated"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reset.Text, `"translation_stage":"untranslated"`) {
		t.Fatal(reset.Text)
	}
}
func TestPatchFailClosedAndAddressByHash(t *testing.T) {
	row := `{"item_key":"2","ja":"原文","zh":null,"status":"pending"}`
	cases := []struct {
		name, text string
		body       map[string]any
		code       string
	}{
		{"bad unrelated line", row + "\n{bad}", nil, "invalid_json"},
		{"non-object", row + "\n[]", nil, "invalid_json"},
		{"stale source", row, map[string]any{"source_sha256": strings.Repeat("a", 64)}, "source_changed"},
		{"duplicate match", row + "\n" + row, nil, "ambiguous"},
		{"missing translation", strings.Replace(row, `"zh":null,`, "", 1), nil, "field_missing"},
		{"duplicate field", strings.Replace(row, `"zh":null`, `"zh":null,"zh":"shadow"`, 1), nil, "ambiguous_field"},
		{"object translation", strings.Replace(row, "null", "{}", 1), nil, "field_not_string"},
		{"invalid status", row, map[string]any{"status": "not_needed"}, "invalid_edit"},
		{"bad identity", row, map[string]any{"identity_field": " "}, "invalid_edit"},
		{"boolean item", row, map[string]any{"item_key": true}, "invalid_edit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := PatchText(tc.text, patchBody("原文", tc.body))
			if codeOf(err) != tc.code {
				t.Fatalf("got %v, want %s", err, tc.code)
			}
		})
	}
	differing := strings.Replace(row, "原文", "違う", 1) + "\n" + row
	patch, err := PatchText(differing, patchBody("原文", nil))
	if err != nil || patch.LineNumber != 2 {
		t.Fatalf("%#v %v", patch, err)
	}
	numeric := strings.Replace(row, `"item_key":"2"`, `"index":126`, 1)
	patch, err = PatchText(numeric, patchBody("原文", map[string]any{"identity_field": "index", "item_key": 126}))
	if err != nil || patch.LineNumber != 1 {
		t.Fatalf("%#v %v", patch, err)
	}
}
func TestManifestJavaScriptSerialization(t *testing.T) {
	text := `{"z":"\ud800","2":"two","1":"one","slots":[{"ja":"原文","translation":"前","status":"pending"}]}`
	patch, err := PatchText(text, patchBody("原文", map[string]any{"kind": "manifest", "manifest_index": 0, "status": nil}))
	if err != nil {
		t.Fatal(err)
	}
	expected := "{\n  \"1\": \"one\",\n  \"2\": \"two\",\n  \"z\": \"\\ud800\",\n  \"slots\": [\n    {\n      \"ja\": \"原文\",\n      \"translation\": \"人工修订\",\n      \"status\": \"pending\"\n    }\n  ]\n}\n"
	if patch.Text != expected || patch.LineNumber != nil || fmt.Sprint(patch.Previous) != "前" || fmt.Sprint(patch.PreviousStatus) != "pending" {
		t.Fatalf("%#v\n%s", patch, patch.Text)
	}
}

func TestUTF16IdentitySelection(t *testing.T) {
	body := []byte(`{"kind":"jsonl","item_key":"\ud800","source_sha256":"4b68ab3847feda7d6c62c1fbcbeebfa35eab7351ed5e78f4ddadea5df64b8015","translation":"PATCHED"}`)
	other := `{"item_key":"\ud801","ja":"X","zh":""}`
	if _, err := PatchText(other, body); codeOf(err) != "not_found" {
		t.Fatalf("different lone surrogate matched: %v", err)
	}
	exact := `{"item_key":"\ud800","ja":"X","zh":""}`
	patch, err := PatchText(other+"\n"+exact+"\n", body)
	if err != nil || patch.LineNumber != 2 {
		t.Fatalf("exact surrogate identity not selected: %#v %v", patch, err)
	}
	if patch.Text != other+"\n"+strings.Replace(exact, `"zh":""`, `"zh":"PATCHED"`, 1)+"\n" {
		t.Fatal("wrong row or unrelated bytes changed", patch.Text)
	}
	propertyBody := []byte(strings.Replace(string(body), `"kind":"jsonl"`, `"kind":"jsonl","identity_field":" \ud800\u00a0"`, 1))
	propertyRow := `{"\ud801":"\ud800","ja":"X","zh":""}`
	if _, err := PatchText(propertyRow, propertyBody); codeOf(err) != "not_found" {
		t.Fatalf("different UTF-16 property matched: %v", err)
	}
	propertyRow = strings.Replace(propertyRow, `"\ud801":`, `"\ud800":`, 1)
	if patch, err := PatchText(propertyRow, propertyBody); err != nil || !strings.Contains(patch.Text, `"zh":"PATCHED"`) {
		t.Fatalf("trimmed UTF-16 property failed: %#v %v", patch, err)
	}
}
