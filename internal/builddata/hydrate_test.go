package builddata

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func hydrateTestCatalog(sha string) Object {
	path := "images/original/complete/" + sha + ".webp"
	return Object{
		"schema_version": 1,
		"kind":           "source-complete-originals",
		"images": []any{
			Object{
				"task_id": "ex4c00001.unity3d:complete-comic", "bundle": "ex4c00001.unity3d",
				"status": "original_only", "image_layout": "complete",
				"dimensions": Object{"width": 1, "height": 1},
				"original":   Object{"relative_path": path, "sha256": sha},
			},
		},
	}
}

func hydrateTestDependencies(server *httptest.Server) hydrateDependencies {
	return hydrateDependencies{
		rawBaseURL: server.URL,
		fetch: func(ctx context.Context, url string) (*http.Response, error) {
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return nil, err
			}
			return server.Client().Do(request)
		},
		workers: 4,
	}
}

func TestHydrateOriginalsFixedCommitAndRestart(t *testing.T) {
	root := t.TempDir()
	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	relative := "images/original/complete/" + sha + ".webp"
	imageTestWriteJSON(t, root, "manifests/image-originals.manifest.json", hydrateTestCatalog(sha))
	revision := strings.Repeat("a", 40)
	settings := Settings{AssetsRoot: root, AssetsRepo: "example/assets", Ref: revision}

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		want := "/example/assets/" + revision + "/" + relative
		if request.URL.Path != want {
			t.Errorf("request path = %q, want %q", request.URL.Path, want)
		}
		writer.Header().Set("Content-Type", "image/webp")
		_, _ = writer.Write(png)
	}))
	defer server.Close()
	deps := hydrateTestDependencies(server)

	if err := hydrateOriginals(settings, nil, deps); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatalf("requests after first hydration = %d, want 1", requests.Load())
	}
	destination := filepath.Join(root, filepath.FromSlash(relative))
	installed, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if string(installed) != string(png) {
		t.Fatal("hydrated bytes differ")
	}

	if err := hydrateOriginals(settings, nil, deps); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatalf("second hydration made an unnecessary request (%d)", requests.Load())
	}

	if err := os.WriteFile(destination, []byte("modified"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := hydrateOriginals(settings, nil, deps); err == nil ||
		!strings.Contains(err.Error(), "哈希不一致") {
		t.Fatalf("corrupt local original was not refused: %v", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("corrupt local original caused a download (%d)", requests.Load())
	}
	unchanged, _ := os.ReadFile(destination)
	if string(unchanged) != "modified" {
		t.Fatal("corrupt existing original was overwritten")
	}

	if err := HydrateOriginals(Settings{AssetsRoot: root, AssetsRepo: "example/assets", Ref: "main"}); err == nil ||
		!strings.Contains(err.Error(), "固定提交") {
		t.Fatalf("mutable ref was accepted: %v", err)
	}
	if err := HydrateOriginals(Settings{
		AssetsRoot: root, AssetsRepo: "example/assets", Ref: strings.Repeat("A", 40),
	}); err == nil || !strings.Contains(err.Error(), "固定提交") {
		t.Fatalf("non-canonical commit was accepted: %v", err)
	}
}

func TestHydrateOriginalsBadResponseAndRestart(t *testing.T) {
	root := t.TempDir()
	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	imageTestWriteJSON(t, root, "manifests/image-originals.manifest.json", hydrateTestCatalog(sha))
	settings := Settings{
		AssetsRoot: root, AssetsRepo: "example/assets", Ref: strings.Repeat("b", 40),
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if requests.Add(1) <= hydrateAttempts {
			_, _ = writer.Write([]byte("damaged"))
			return
		}
		_, _ = writer.Write(png)
	}))
	defer server.Close()
	deps := hydrateTestDependencies(server)

	if err := hydrateOriginals(settings, nil, deps); err == nil ||
		!strings.Contains(err.Error(), "哈希不一致") {
		t.Fatalf("damaged response was accepted: %v", err)
	}
	if requests.Load() != hydrateAttempts {
		t.Fatalf("failed hydration attempts = %d, want %d", requests.Load(), hydrateAttempts)
	}
	destinationDir := filepath.Join(root, "images", "original", "complete")
	entries, err := os.ReadDir(destinationDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed hydration left files behind: %#v", entries)
	}

	if err := hydrateOriginals(settings, nil, deps); err != nil {
		t.Fatalf("restart after corrupt response failed: %v", err)
	}
	installed, err := os.ReadFile(filepath.Join(destinationDir, sha+".webp"))
	if err != nil {
		t.Fatal(err)
	}
	if string(installed) != string(png) {
		t.Fatal("restart installed corrupt bytes")
	}
	entries, err = os.ReadDir(destinationDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != sha+".webp" {
		t.Fatalf("restart left temporary files: %#v", entries)
	}
}

func TestHydrateOriginalsConcurrentInstall(t *testing.T) {
	root := t.TempDir()
	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	catalog := hydrateTestCatalog(sha)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		time.Sleep(25 * time.Millisecond)
		_, _ = writer.Write(png)
	}))
	defer server.Close()
	deps := hydrateTestDependencies(server)
	settings := Settings{
		AssetsRoot: root, AssetsRepo: "example/assets", Ref: strings.Repeat("c", 40),
	}
	var wait sync.WaitGroup
	errors := make(chan error, 2)
	for index := 0; index < 2; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			errors <- hydrateOriginals(settings, catalog, deps)
		}()
	}
	wait.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	destinationDir := filepath.Join(root, "images", "original", "complete")
	entries, err := os.ReadDir(destinationDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != sha+".webp" {
		t.Fatalf("concurrent install entries = %#v", entries)
	}
	installed, err := os.ReadFile(filepath.Join(destinationDir, sha+".webp"))
	if err != nil {
		t.Fatal(err)
	}
	if string(installed) != string(png) {
		t.Fatal("concurrent install bytes differ")
	}
	if requests.Load() < 1 || requests.Load() > 2 {
		t.Fatalf("concurrent request count = %d, want 1 or 2", requests.Load())
	}
}

func TestHydrateOriginalsExternalRootAndCatalogDedupe(t *testing.T) {
	assetsRoot := t.TempDir()
	cacheRoot := filepath.Join(t.TempDir(), "complete-cache")
	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	catalog := hydrateTestCatalog(sha)
	duplicate := Obj(Clone(catalog))
	duplicate["images"] = append(Arr(catalog["images"]), Clone(Arr(catalog["images"])[0]))
	imageTestWriteJSON(t, assetsRoot, "manifests/image-originals.manifest.json", catalog)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		_, _ = writer.Write(png)
	}))
	defer server.Close()
	settings := Settings{
		AssetsRoot: assetsRoot, CompleteOriginalsRoot: cacheRoot,
		AssetsRepo: "example/assets", Ref: strings.Repeat("d", 40),
	}
	if err := hydrateOriginals(settings, duplicate, hydrateTestDependencies(server)); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatalf("deduped catalog request count = %d, want 1", requests.Load())
	}
	cached := filepath.Join(cacheRoot, sha+".webp")
	if installed, err := os.ReadFile(cached); err != nil || string(installed) != string(png) {
		t.Fatalf("external cache install err=%v", err)
	}
	if entries, err := os.ReadDir(cacheRoot); err != nil || len(entries) != 1 {
		t.Fatalf("external cache entries=%#v err=%v", entries, err)
	}
	if err := hydrateOriginals(settings, duplicate, hydrateTestDependencies(server)); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatalf("second external hydration downloaded again (%d)", requests.Load())
	}
	index, err := BuildImageIndex([]any{}, ImageOptions{
		AssetsRoot: assetsRoot, CompleteOriginalsRoot: cacheRoot,
	})
	if err != nil {
		t.Fatal(err)
	}
	row := imageTestRow(t, index, "ex4c00001.unity3d:complete-comic")
	if !ImageDisplayReady(row, "original") {
		t.Fatalf("hydrated external original is not display-ready: %#v", row)
	}
}

func TestHydrateOriginalsCatalogAbsentAndSizeLimit(t *testing.T) {
	root := t.TempDir()
	settings := Settings{
		AssetsRoot: root, AssetsRepo: "example/assets", Ref: strings.Repeat("e", 40),
	}
	var requests atomic.Int32
	deps := hydrateDependencies{
		fetch: func(context.Context, string) (*http.Response, error) {
			requests.Add(1)
			return nil, os.ErrNotExist
		},
		workers: 4,
	}
	if err := hydrateOriginals(settings, nil, deps); err != nil {
		t.Fatalf("absent catalog should be a no-op: %v", err)
	}
	if requests.Load() != 0 {
		t.Fatal("absent catalog made a network request")
	}
	if err := hydrateOriginals(Settings{
		AssetsRoot: root, AssetsRepo: "bad repo", Ref: strings.Repeat("e", 40),
	}, nil, deps); err == nil {
		t.Fatal("invalid repository was accepted")
	}

	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	imageTestWriteJSON(t, root, "manifests/image-originals.manifest.json", hydrateTestCatalog(sha))
	oversizedDeps := hydrateDependencies{
		fetch: func(context.Context, string) (*http.Response, error) {
			requests.Add(1)
			return &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: hydrateMaxBytes + 1,
				Body:          io.NopCloser(strings.NewReader("x")),
			}, nil
		},
		workers: 4,
	}
	requests.Store(0)
	if err := hydrateOriginals(settings, nil, oversizedDeps); err == nil ||
		!strings.Contains(err.Error(), "超过大小限制") {
		t.Fatalf("oversized response was accepted: %v", err)
	}
	if requests.Load() != hydrateAttempts {
		t.Fatalf("oversized attempts = %d, want %d", requests.Load(), hydrateAttempts)
	}
	if _, err := os.Stat(filepath.Join(root, "images", "original", "complete", sha+".webp")); !os.IsNotExist(err) {
		t.Fatalf("oversized response left a destination: %v", err)
	}
}
