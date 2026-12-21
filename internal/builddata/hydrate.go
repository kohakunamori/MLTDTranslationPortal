package builddata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	hydrateMaxBytes    int64 = 80 * 1024 * 1024
	hydrateAttempts          = 3
	hydrateWorkerCount       = 4
	hydrateTimeout           = 120 * time.Second
)

var (
	hydrateRawBaseURL = "https://raw.githubusercontent.com"
	hydrateHTTPClient = &http.Client{Timeout: hydrateTimeout}
	hydrateFetchImage = func(ctx context.Context, url string) (*http.Response, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		return hydrateHTTPClient.Do(request)
	}
)

type hydrateImage struct {
	path string
	sha  string
}

type hydrateDependencies struct {
	rawBaseURL string
	fetch      func(context.Context, string) (*http.Response, error)
	workers    int
}

// HydrateOriginals restores the content-addressed complete originals named by
// manifests/image-originals.manifest.json from an immutable source revision.
// AssetsRoot must already exist; an external CompleteOriginalsRoot is created
// when needed.
func HydrateOriginals(settings Settings) error {
	return hydrateOriginals(settings, nil, hydrateDependencies{})
}

func hydrateOriginals(settings Settings, supplied Object, deps hydrateDependencies) error {
	if settings.AssetsRoot == "" || !validRepository(settings.AssetsRepo) ||
		!imageRevisionPattern.MatchString(settings.Ref) || len(settings.Ref) != 40 ||
		strings.ToLower(settings.Ref) != settings.Ref {
		return fmt.Errorf("原图恢复需要资源仓和固定提交")
	}
	if deps.rawBaseURL == "" {
		deps.rawBaseURL = hydrateRawBaseURL
	}
	if deps.fetch == nil {
		deps.fetch = hydrateFetchImage
	}
	if deps.workers == 0 {
		deps.workers = hydrateWorkerCount
	}
	if deps.workers < 1 || deps.workers > 8 {
		return fmt.Errorf("原图恢复并发数不合法")
	}

	assetsRoot, err := realPath(settings.AssetsRoot)
	if err != nil {
		return fmt.Errorf("解析资源目录: %w", err)
	}
	storageRoot := assetsRoot
	if settings.CompleteOriginalsRoot != "" {
		if err := os.MkdirAll(settings.CompleteOriginalsRoot, 0o755); err != nil {
			return fmt.Errorf("创建完整原图缓存: %w", err)
		}
		storageRoot, err = realPath(settings.CompleteOriginalsRoot)
		if err != nil {
			return fmt.Errorf("解析完整原图缓存: %w", err)
		}
	}

	catalog := supplied
	if catalog == nil {
		catalogPath := filepath.Join(assetsRoot, "manifests", "image-originals.manifest.json")
		if _, err := os.Stat(catalogPath); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		value, err := ReadJSON(catalogPath)
		if err != nil {
			return err
		}
		catalog = Obj(value)
	}
	images, imagesOK := primitiveAnySlice(catalog["images"])
	if !jsonNumberEquals(catalog["schema_version"], 1) ||
		Str(catalog["kind"]) != "source-complete-originals" || !imagesOK {
		return fmt.Errorf("完整原图目录格式不正确")
	}

	references := map[string]string{}
	for _, raw := range images {
		task := Obj(raw)
		original := Obj(task["original"])
		sha := Str(original["sha256"])
		imagePath := Str(original["relative_path"])
		if !imageSHA256Pattern.MatchString(sha) ||
			imagePath != "images/original/complete/"+sha+".webp" ||
			Str(task["image_layout"]) != "complete" {
			return fmt.Errorf("完整原图来源不合法：%s", Str(task["task_id"]))
		}
		references[imagePath] = sha
	}

	paths := make([]string, 0, len(references))
	for imagePath := range references {
		paths = append(paths, imagePath)
	}
	sort.Strings(paths)
	tasks := make([]hydrateImage, 0, len(paths))
	for _, imagePath := range paths {
		tasks = append(tasks, hydrateImage{path: imagePath, sha: references[imagePath]})
	}
	if len(tasks) == 0 {
		return nil
	}

	jobs := make(chan hydrateImage, len(tasks))
	for _, task := range tasks {
		jobs <- task
	}
	close(jobs)

	workerCount := deps.workers
	if workerCount > len(tasks) {
		workerCount = len(tasks)
	}
	errs := make(chan error, len(tasks))
	var wait sync.WaitGroup
	for index := 0; index < workerCount; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for task := range jobs {
				if err := hydrateOneImage(settings, storageRoot, deps, task); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func validRepository(repository string) bool {
	parts := strings.Split(repository, "/")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, char := range part {
			if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
				(char >= '0' && char <= '9') || char == '_' || char == '.' || char == '-' {
				continue
			}
			return false
		}
	}
	return true
}

func hydrateOneImage(settings Settings, storageRoot string, deps hydrateDependencies, task hydrateImage) error {
	destination := filepath.Join(storageRoot, filepath.FromSlash(task.path))
	if settings.CompleteOriginalsRoot != "" {
		destination = filepath.Join(storageRoot, task.sha+".webp")
	}
	if err := ensureHydrationDirectory(storageRoot, filepath.Dir(destination)); err != nil {
		return fmt.Errorf("创建完整原图目录：%w", err)
	}
	parent, err := realPath(filepath.Dir(destination))
	if err != nil {
		return err
	}
	if !isWithin(storageRoot, parent) {
		return fmt.Errorf("完整原图目录越界")
	}
	destination = filepath.Join(parent, filepath.Base(destination))

	if _, err := os.Stat(destination); err == nil {
		return verifyHydratedOriginal(storageRoot, destination, task)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	var lastError error
	for attempt := 0; attempt < hydrateAttempts; attempt++ {
		fetched, err := fetchHydratedOriginal(settings, storageRoot, deps, task, destination)
		if err == nil {
			_ = fetched
			return nil
		}
		lastError = err
	}
	return lastError
}

func verifyHydratedOriginal(storageRoot, destination string, task hydrateImage) error {
	resolved, err := realPath(destination)
	if err != nil {
		return err
	}
	if !isWithin(storageRoot, resolved) {
		return fmt.Errorf("完整原图目录越界")
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("完整原图不是普通文件：%s", task.path)
	}
	digest, err := digestFile(resolved)
	if err != nil {
		return err
	}
	if digest != task.sha {
		return fmt.Errorf("完整原图哈希不一致：%s", task.path)
	}
	return nil
}

func fetchHydratedOriginal(settings Settings, storageRoot string, deps hydrateDependencies, task hydrateImage, destination string) (bool, error) {
	temporary, err := os.CreateTemp(filepath.Dir(destination), "."+task.sha+".*.part")
	if err != nil {
		return false, err
	}
	if err := temporary.Chmod(0o644); err != nil {
		_ = temporary.Close()
		_ = os.Remove(temporary.Name())
		return false, err
	}
	temporaryPath := temporary.Name()
	keepTemporary := false
	defer func() {
		_ = temporary.Close()
		if !keepTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()

	url := strings.TrimRight(deps.rawBaseURL, "/") + "/" + settings.AssetsRepo + "/" +
		settings.Ref + "/" + task.path
	ctx, cancel := context.WithTimeout(context.Background(), hydrateTimeout)
	defer cancel()
	response, err := deps.fetch(ctx, url)
	if err != nil {
		return false, fmt.Errorf("下载原图失败：%s：%w", task.path, err)
	}
	if response.Body == nil {
		return false, fmt.Errorf("下载原图响应为空：%s", task.path)
	}
	defer response.Body.Close()
	if response.ContentLength > hydrateMaxBytes {
		return false, fmt.Errorf("原图文件超过大小限制")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return false, fmt.Errorf("下载原图 HTTP %d：%s", response.StatusCode, task.path)
	}

	hasher := sha256.New()
	limited := &io.LimitedReader{R: response.Body, N: hydrateMaxBytes + 1}
	written, err := io.Copy(io.MultiWriter(temporary, hasher), limited)
	if err != nil {
		return false, fmt.Errorf("写入原图失败：%s：%w", task.path, err)
	}
	if written > hydrateMaxBytes {
		return false, fmt.Errorf("原图文件超过大小限制")
	}
	if err := temporary.Close(); err != nil {
		return false, err
	}
	if hex.EncodeToString(hasher.Sum(nil)) != task.sha {
		return false, fmt.Errorf("下载原图哈希不一致：%s", task.path)
	}

	if err := os.Link(temporaryPath, destination); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return false, err
		}
		if err := verifyHydratedOriginal(storageRoot, destination, task); err != nil {
			return false, err
		}
	}
	if err := os.Remove(temporaryPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	keepTemporary = true
	return true, nil
}

func digestFile(filename string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func ensureHydrationDirectory(storageRoot, directory string) error {
	relative, err := filepath.Rel(storageRoot, directory)
	if err != nil || filepath.IsAbs(relative) || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("完整原图目录越界")
	}
	if relative == "." {
		return nil
	}
	current := storageRoot
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		if component == "" || component == "." || component == ".." {
			return fmt.Errorf("完整原图目录越界")
		}
		current = filepath.Join(current, component)
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, os.ErrNotExist) {
			if mkdirErr := os.Mkdir(current, 0o755); mkdirErr != nil && !errors.Is(mkdirErr, os.ErrExist) {
				return mkdirErr
			}
			info, statErr = os.Lstat(current)
		}
		if statErr != nil {
			return statErr
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("完整原图目录越界")
		}
		resolved, resolveErr := realPath(current)
		if resolveErr != nil {
			return resolveErr
		}
		if !isWithin(storageRoot, resolved) {
			return fmt.Errorf("完整原图目录越界")
		}
	}
	return nil
}

func realPath(name string) (string, error) {
	absolute, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	return filepath.Clean(resolved), nil
}

func isWithin(root, candidate string) bool {
	if runtime.GOOS == "windows" {
		root = strings.ToLower(root)
		candidate = strings.ToLower(candidate)
	}
	relative, err := filepath.Rel(root, candidate)
	if err != nil || filepath.IsAbs(relative) {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
