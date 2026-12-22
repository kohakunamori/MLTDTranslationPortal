package builddata

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestStreamedGeneratorMatchesCollectedTreeAndReadOnlyCheck(t *testing.T) {
	settings := fixtureSettings(t)
	expected, err := Build(settings)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "published")
	sink := newWritingSink(root)
	actual, err := BuildToSink(settings, sink)
	if err != nil {
		t.Fatal(err)
	}
	if actual.Files != nil || sink.Count() != len(expected.Files) {
		t.Fatalf("streamed build retained output or changed count: files=%d count=%d want=%d", len(actual.Files), sink.Count(), len(expected.Files))
	}
	if !reflect.DeepEqual(actual.Portal, expected.Portal) || !reflect.DeepEqual(actual.Warnings, expected.Warnings) || !reflect.DeepEqual(actual.Notes, expected.Notes) {
		t.Fatal("streamed build changed metadata or diagnostics")
	}
	for name, expectedBytes := range expected.Files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(raw, expectedBytes) {
			t.Fatalf("streamed output differs at %s: %v", name, err)
		}
	}
	portalPath := filepath.Join(root, "portal.json")
	changedTime := bytes.Replace(expected.Files["portal.json"], []byte(fixtureGeneratedAt), []byte("2026-02-02T00:00:00Z"), 1)
	if err := os.WriteFile(portalPath, changedTime, 0o644); err != nil {
		t.Fatal(err)
	}
	compare, err := newCompareSink(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildToSink(settings, compare); err != nil || len(compare.finish()) != 0 {
		t.Fatalf("check changed generated_at normalization: %v %v", err, compare.drift)
	}
	if raw, err := os.ReadFile(portalPath); err != nil || !bytes.Equal(raw, changedTime) {
		t.Fatal("comparison wrote the existing tree")
	}
	missing := "library/index.json"
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(missing))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "extra.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	compare, err = newCompareSink(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildToSink(settings, compare); err != nil {
		t.Fatal(err)
	}
	want, err := CompareOutput(root, expected.Files)
	if err != nil || !reflect.DeepEqual(compare.finish(), want) || len(want) != 2 {
		t.Fatalf("streamed drift differs: got=%v want=%v error=%v", compare.drift, want, err)
	}
}

type failingDocumentSink struct {
	DocumentSink
	err error
}

func (s failingDocumentSink) Put(name string, raw []byte) error {
	if s.Count() == 2 {
		return s.err
	}
	return s.DocumentSink.Put(name, raw)
}

func TestGeneratorPropagatesFailureAfterPartialStaging(t *testing.T) {
	parent := t.TempDir()
	published := filepath.Join(parent, "published")
	if err := os.Mkdir(published, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(published, "previous.json")
	if err := os.WriteFile(marker, []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	staging, err := newOutputStaging(published)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staging)
	failure := errors.New("owned sink write failure")
	sink := failingDocumentSink{DocumentSink: newWritingSink(staging), err: failure}
	output, err := BuildToSink(fixtureSettings(t), sink)
	if output != nil || !errors.Is(err, failure) || sink.Count() != 2 {
		t.Fatalf("partial write error was lost: output=%v error=%v count=%d", output, err, sink.Count())
	}
	if raw, err := os.ReadFile(marker); err != nil || string(raw) != "previous" {
		t.Fatal("partial staging changed the published tree")
	}
}

func TestPublishStagedOutputRestoresPreviousOnRenameFailure(t *testing.T) {
	parent := t.TempDir()
	published := filepath.Join(parent, "published")
	if err := os.Mkdir(published, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(published, "previous.json")
	if err := os.WriteFile(marker, []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	staging, err := newOutputStaging(published)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staging)
	failure := errors.New("owned publication rename failure")
	rename := func(source, target string) error {
		if source == staging {
			return failure
		}
		return os.Rename(source, target)
	}
	if err := publishStagedOutputRenaming(published, staging, rename); !errors.Is(err, failure) {
		t.Fatalf("rename failure was not reported: %v", err)
	}
	if raw, err := os.ReadFile(marker); err != nil || string(raw) != "previous" {
		t.Fatal("rename failure did not restore the previous tree")
	}
}

func TestStaticPublicationChangesOnlyCompletedRootPermissions(t *testing.T) {
	parent := t.TempDir()
	published := filepath.Join(parent, "published")
	staging, err := newOutputStaging(published)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staging)
	if runtime.GOOS != "windows" {
		info, err := os.Stat(staging)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("in-progress staging is not private: %v", err)
		}
	}
	if err := newWritingSink(staging).Put("library/index.json", []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	if err := publishStagedOutput(published, staging); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(published)
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Fatalf("completed root is not readable by the web-server account: %v", err)
		}
	}
	if raw, err := os.ReadFile(filepath.Join(published, "library/index.json")); err != nil || string(raw) != "{}\n" {
		t.Fatal("permissions changed output bytes")
	}
	if err := publishStagedOutput(published, filepath.Join(parent, "missing")); err == nil {
		t.Fatal("missing staging was published")
	}
	if raw, err := os.ReadFile(filepath.Join(published, "library/index.json")); err != nil || string(raw) != "{}\n" {
		t.Fatal("missing staging changed the existing tree")
	}
}

func TestStreamingCLIAndStrictFailurePreservePublication(t *testing.T) {
	settings := fixtureSettings(t)
	out := filepath.Join(t.TempDir(), "published")
	args := []string{"--assets-root", settings.AssetsRoot, "--client-root", settings.ClientRoot, "--generated-at", settings.GeneratedAt, "--portal-commit", settings.PortalCommit, "--out", out}
	var stdout, stderr bytes.Buffer
	if code := RunCLI(args, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "写出") {
		t.Fatalf("streaming CLI failed: code=%d stdout=%s stderr=%s", code, &stdout, &stderr)
	}
	stdout.Reset()
	stderr.Reset()
	if code := RunCLI(append(append([]string{}, args...), "--check"), &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "漂移 0 处") {
		t.Fatalf("streaming CLI check failed: code=%d stdout=%s stderr=%s", code, &stdout, &stderr)
	}
	previous, err := os.ReadFile(filepath.Join(out, "portal.json"))
	if err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	// The fixture deliberately has incomplete song warnings. Strict rejection
	// happens after every document was staged, before publication.
	if code := RunCLI(append(append([]string{}, args...), "--strict"), &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "--strict") {
		t.Fatalf("strict warning did not refuse: code=%d stderr=%s", code, &stderr)
	}
	if raw, err := os.ReadFile(filepath.Join(out, "portal.json")); err != nil || !bytes.Equal(raw, previous) {
		t.Fatal("strict failure replaced the previous tree")
	}
	staging, err := filepath.Glob(out + ".staging-*")
	if err != nil || len(staging) != 0 {
		t.Fatal("CLI failure left staging directories")
	}
}
