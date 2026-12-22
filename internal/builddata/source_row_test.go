package builddata

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestTypedSourceRowPacksProductionValues(t *testing.T) {
	for _, slot := range []any{nil, 3, float64(3)} {
		original := Object{
			"slot_index": slot, "item_key": "01", "identity_field": "item_key",
			"version": float64(1080150), "source": "原文", "translation": "译文",
			"status": "accepted", "source_sha256": strings.Repeat("a", 64), "category": "story",
			"idol": Object{"code": "one"}, "repo_path": "locales/story/one.jsonl", "line": 2, "manifest_index": 1,
		}
		compact := packSourceRow(original)
		if compact.legacy != nil || !reflect.DeepEqual(compact.object(), original) {
			t.Fatalf("production row was not compacted exactly: %#v", compact.object())
		}
	}
}

func TestCompactSourceRowPreservesScalarAndOptionalFields(t *testing.T) {
	for _, manifest := range []Object{{}, {"manifest_index": nil}, {"manifest_index": json.Number("9007199254740993")}} {
		original := Object{
			"slot_index": nil, "item_key": "01", "identity_field": "item_key",
			"version": json.Number("1080150"), "source": "原文", "translation": nil,
			"status": "untranslated", "source_sha256": "source", "category": "story",
			"idol": nil, "repo_path": "locales/story/one.jsonl", "line": 2,
		}
		for key, value := range manifest {
			original[key] = value
		}
		compact := packSourceRow(original)
		if !reflect.DeepEqual(compact.object(), original) {
			t.Fatalf("compact row changed value or presence: %#v", compact.object())
		}
		for key, value := range original {
			if !reflect.DeepEqual(compact.get(key), value) {
				t.Fatalf("compact field changed at %s", key)
			}
		}
		_, hasManifest := original["manifest_index"]
		if compact.hasManifestIndex() != hasManifest || compact.get("unknown") != nil {
			t.Fatal("optional field presence changed")
		}
		record := Object{"first_index": 1, "category": "story", "edit": Object{"path": original["repo_path"]}}
		public, err := RenderDocument(bundleDocument(Bundle{Record: record, Rows: []Object{original}}))
		if err != nil {
			t.Fatal(err)
		}
		private, err := RenderDocument(bundleDocument(Bundle{Record: record, sourceRows: []sourceRow{compact}}))
		if err != nil || !bytes.Equal(public, private) {
			t.Fatalf("public and compact bundle bytes differ: %v", err)
		}
	}
}
