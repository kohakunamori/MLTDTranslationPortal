package builddata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPublishOutputConfinementAndPreservation(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "published")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "previous.json")
	if err := os.WriteFile(marker, []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := []string{"../escape", "nested/../../escape", filepath.Join(parent, "escape"), ".", "invalid\x00name"}
	if volume := filepath.VolumeName(parent); volume != "" {
		paths = append(paths, volume+"escape")
	}
	for _, path := range paths {
		if err := PublishOutput(root, map[string][]byte{path: []byte("outside")}); err == nil {
			t.Fatalf("accepted unsafe output %q", path)
		}
		if raw, err := os.ReadFile(marker); err != nil || string(raw) != "previous" {
			t.Fatalf("failed publication changed previous output: %q %v", raw, err)
		}
		if _, err := os.Stat(filepath.Join(parent, "escape")); !os.IsNotExist(err) {
			t.Fatalf("failed publication wrote outside staging: %v", err)
		}
	}
	if err := PublishOutput(root, map[string][]byte{"nested/current.json": []byte("current")}); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(root, "nested", "current.json")); err != nil || string(raw) != "current" {
		t.Fatalf("valid publication failed: %q %v", raw, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("old output remained after publication: %v", err)
	}
}
