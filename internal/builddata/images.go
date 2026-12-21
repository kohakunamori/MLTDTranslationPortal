package builddata

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const (
	maxImagePixels          int64 = 16_777_216
	maxSubmissionBytes            = 12 * 1024 * 1024
	imageStatusLocalized          = "localized"
	imageStatusOriginalOnly       = "original_only"
	imageStatusPending            = "pending"
	imageStatusDerived            = "derived"
	imageStatusNotNeeded          = "not_needed"
)

var (
	imageExtensionPattern = regexp.MustCompile(`(?i)\.(png|jpe?g|webp)$`)
	imageTextureIDPattern = regexp.MustCompile(`^(-?\d+)(?:_|\.)`)
	imageSHA256Pattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	imageRevisionPattern  = regexp.MustCompile(`^[a-zA-Z0-9-]{1,80}$`)
	imageCompletePattern  = regexp.MustCompile(`^[a-f0-9]{64}\.webp$`)
	imageThumbnailTitle   = regexp.MustCompile(`_(title|logo)\b`)
	imageUnity3D          = regexp.MustCompile(`(?i)\.unity3d$`)
)

var imageFamilyCategory = map[string]string{
	"event_banners": "event",
	"costume_sale":  "costume",
	"tutorial":      "tutorial",
	"ex4c":          "comic",
	"exwb":          "whiteboard",
	"hitokoma":      "hitokoma",
	"talk_stamps":   "stamp",
	"titles_logos":  "title",
}

var imageStatusOrder = []string{
	imageStatusLocalized,
	imageStatusOriginalOnly,
	imageStatusPending,
	imageStatusDerived,
	imageStatusNotNeeded,
}

var imageStatusNames = map[string]string{
	imageStatusLocalized:    "已汉化",
	imageStatusOriginalOnly: "未汉化",
	imageStatusPending:      "待确认",
	imageStatusDerived:      "缩略图",
	imageStatusNotNeeded:    "无需汉化",
}

type imageFile struct {
	rel  string
	full string
}

type imageHashCacheEntry struct {
	Size      int64   `json:"size"`
	MtimeMS   float64 `json:"mtimeMs"`
	SHA       string  `json:"sha"`
	HeaderHex string  `json:"headerHex"`
}

type imageIndexBuilder struct {
	opts           ImageOptions
	rules          Object
	order          []string
	warnings       *[]string
	notes          *[]string
	mediaBase      string
	files          map[string]string
	completePaths  map[string]bool
	normalized     map[string]Object
	byOriginalPath map[string][]Object
	originalIssues map[string]string
	hashCache      map[string]imageHashCacheEntry
	hashCacheDirty bool
	hashCachePath  string
}

var (
	imageCompositionsOnce sync.Once
	imageCompositions     Object
	imageCompositionsErr  error
)

// BuildImageIndex materializes the browser image-index semantics from the
// approved task manifest, complete-original catalogue, coverage inventory,
// review decisions, and pending submissions.
func BuildImageIndex(payload any, opts ImageOptions) (Object, error) {
	rules, order, err := imageTaxonomy(opts.Metadata)
	if err != nil {
		return nil, err
	}
	warnings := opts.Warnings
	if warnings == nil {
		value := []string{}
		warnings = &value
	}
	notes := opts.Notes
	if notes == nil {
		value := []string{}
		notes = &value
	}
	builder := &imageIndexBuilder{
		opts:           opts,
		rules:          rules,
		order:          order,
		warnings:       warnings,
		notes:          notes,
		mediaBase:      strings.TrimRight(opts.ImageBase, "/"),
		files:          map[string]string{},
		completePaths:  map[string]bool{},
		normalized:     map[string]Object{},
		byOriginalPath: map[string][]Object{},
		originalIssues: map[string]string{},
		hashCache:      map[string]imageHashCacheEntry{},
	}

	if opts.AssetsRoot != "" {
		entries, err := walkImageFiles(filepath.Join(opts.AssetsRoot, "images", "original"))
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			builder.files["images/original/"+entry.rel] = entry.full
		}
	}
	if opts.CompleteOriginalsRoot != "" {
		builder.hashCachePath = filepath.Join(opts.CompleteOriginalsRoot, ".hash-cache.json")
		builder.loadHashCache()
		for key := range builder.files {
			if strings.HasPrefix(key, "images/original/complete/") {
				delete(builder.files, key)
			}
		}
		entries, err := os.ReadDir(opts.CompleteOriginalsRoot)
		if err != nil {
			return nil, fmt.Errorf("read complete originals: %w", err)
		}
		for _, entry := range entries {
			if !imageCompletePattern.MatchString(entry.Name()) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				continue
			}
			key := "images/original/complete/" + entry.Name()
			builder.files[key] = filepath.Join(opts.CompleteOriginalsRoot, entry.Name())
			builder.completePaths[key] = true
		}
	}

	tasks, err := imagePayloadTasks(payload)
	if err != nil {
		return nil, err
	}
	for _, task := range tasks {
		builder.normalizeImageTask(task)
	}
	manifestTotal := len(builder.normalized)

	if err := builder.loadPublishedCompleteCatalog(); err != nil {
		return nil, err
	}
	if err := builder.hydrateFileFacts(); err != nil {
		return nil, err
	}
	builder.saveHashCache()
	if err := builder.loadCoverageInventory(); err != nil {
		return nil, err
	}

	rows := make([]Object, 0, len(builder.normalized))
	for _, row := range builder.normalized {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		return Str(rows[i]["task_id"]) < Str(rows[j]["task_id"])
	})
	if err := applyImageCompositions(rows); err != nil {
		return nil, err
	}
	if err := builder.loadAndApplyReviews(rows); err != nil {
		return nil, err
	}
	if err := builder.loadAndApplySubmissions(rows); err != nil {
		return nil, err
	}

	categories := Object{"all": len(rows)}
	for _, id := range order {
		categories[id] = 0
	}
	statuses := Object{"all": len(rows)}
	for _, id := range imageStatusOrder {
		statuses[id] = 0
	}
	for _, row := range rows {
		category := Str(row["category"])
		if _, ok := categories[category]; !ok {
			categories[category] = 0
		}
		categories[category] = Int(categories[category]) + 1
		status := imageStatus(row)
		if _, ok := statuses[status]; !ok {
			statuses[status] = 0
		}
		statuses[status] = Int(statuses[status]) + 1
	}

	textureCount, inventoryCount, thumbnailCount := 0, 0, 0
	for _, row := range rows {
		kind := Str(row["kind"])
		if !strings.HasPrefix(kind, "bundle_") {
			textureCount++
			continue
		}
		switch kind {
		case "bundle_inventory":
			inventoryCount++
		case "bundle_thumbnail":
			thumbnailCount++
		}
	}

	if Int(statuses[imageStatusOriginalOnly]) > 0 {
		appendImageNote(builder.notes, fmt.Sprintf(
			"images: %d 个任务没有中文版文件，列为未汉化", Int(statuses[imageStatusOriginalOnly])))
	}
	if Int(statuses[imageStatusDerived]) > 0 {
		appendImageNote(builder.notes, fmt.Sprintf(
			"images: %d 个缩略图资源包由原图派生，不计入待翻译", Int(statuses[imageStatusDerived])))
	}
	coverageAvailable := false
	var coverageVersion any
	if opts.AssetsRoot != "" {
		coveragePath := filepath.Join(opts.AssetsRoot, "manifests", "localization-coverage.json")
		if _, err := os.Stat(coveragePath); err == nil {
			value, err := ReadJSON(coveragePath)
			if err != nil {
				return nil, err
			}
			coverage := Obj(value)
			if families, ok := coverage["images"].(map[string]any); ok {
				if _, ok := families["families"].(map[string]any); ok {
					coverageAvailable = true
				}
			}
			if version := coverage["asset_version"]; Truth(version) {
				coverageVersion = version
			}
		}
	}
	if !coverageAvailable {
		appendImageNote(builder.notes, "images: 未提供图片覆盖清单，无法列出尚未收录的资源包")
	}

	return Object{
		"total":                  len(rows),
		"manifest_total":         manifestTotal,
		"texture_count":          textureCount,
		"inventory_bundle_count": inventoryCount,
		"thumbnail_bundle_count": thumbnailCount,
		"coverage": Object{
			"available":     coverageAvailable,
			"asset_version": coverageVersion,
		},
		"categories": categories,
		"statuses":   statuses,
		"tasks":      rows,
	}, nil
}

func imageTaxonomy(metadata *Metadata) (Object, []string, error) {
	if metadata != nil && metadata.ImageCategoryRules != nil {
		order := append([]string(nil), metadata.ImageCategoryOrder...)
		if len(order) == 0 {
			order = sortedObjectKeys(metadata.ImageCategoryRules)
		}
		return metadata.ImageCategoryRules, order, nil
	}
	facts, err := Facts()
	if err != nil {
		return nil, nil, err
	}
	rules := Obj(facts["IMAGE_CATEGORY_RULES"])
	if len(rules) == 0 {
		return nil, nil, fmt.Errorf("shared facts have no IMAGE_CATEGORY_RULES")
	}
	order := stringValues(facts["IMAGE_CATEGORY_ORDER"])
	if len(order) == 0 {
		order = sortedObjectKeys(rules)
	}
	return rules, order, nil
}

func imagePayloadTasks(payload any) ([]any, error) {
	if payload == nil {
		return []any{}, nil
	}
	if tasks, ok := primitiveAnySlice(payload); ok {
		return tasks, nil
	}
	if object, ok := payload.(map[string]any); ok {
		if value, present := object["images"]; present && value != nil {
			if tasks, ok := primitiveAnySlice(value); ok {
				return tasks, nil
			}
			return nil, fmt.Errorf("图片清单里找不到 images/tasks 数组")
		}
		if value, present := object["tasks"]; present && value != nil {
			if tasks, ok := primitiveAnySlice(value); ok {
				return tasks, nil
			}
		}
	}
	return nil, fmt.Errorf("图片清单里找不到 images/tasks 数组")
}

func primitiveAnySlice(value any) ([]any, bool) {
	if values, ok := value.([]any); ok {
		return values, true
	}
	if values, ok := value.([]Object); ok {
		result := make([]any, len(values))
		for i, item := range values {
			result[i] = item
		}
		return result, true
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() || rv.Kind() != reflect.Slice {
		return nil, false
	}
	result := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		result[i] = rv.Index(i).Interface()
	}
	return result, true
}

func (builder *imageIndexBuilder) normalizeImageTask(raw any) Object {
	task := Obj(raw)
	idValue := task["id"]
	if candidate, ok := task["task_id"]; ok && candidate != nil {
		idValue = candidate
	}
	taskID := strings.TrimSpace(Str(idValue))
	if taskID == "" {
		appendImageWarning(builder.warnings, "图片任务缺少 task_id，已跳过")
		return nil
	}
	if _, exists := builder.normalized[taskID]; exists {
		appendImageWarning(builder.warnings, fmt.Sprintf("图片任务 %s 重复，已跳过后一条", taskID))
		return nil
	}

	bundle := truthyString(task["bundle"])
	category := ""
	categoryValue := Str(task["category"])
	if categoryValue != "" {
		if _, ok := builder.rules[categoryValue]; ok {
			category = categoryValue
		}
	}
	if category == "" {
		category = detectImageCategory(bundle)
	}
	if category == "" {
		category = "other"
	}
	rule := Obj(builder.rules[category])
	categoryName := Str(rule["icon"]) + " " + Str(rule["name"])

	imagePath := func(side string) string {
		container := Obj(task[side])
		value := truthyString(container["relative_path"])
		if value != "" && !validImagePath(value, side) {
			appendImageWarning(builder.warnings, fmt.Sprintf(
				"图片任务 %s 的 %s 路径非法，已忽略", taskID, side))
			return ""
		}
		return value
	}
	localizedPath := imagePath("localized")
	originalPath := imagePath("original")

	status := ""
	switch rawStatus := Str(task["status"]); rawStatus {
	case imageStatusPending, imageStatusDerived:
		status = rawStatus
	default:
		switch {
		case localizedPath != "":
			status = imageStatusLocalized
		case Str(task["status"]) == imageStatusNotNeeded:
			status = imageStatusNotNeeded
		case task["needs_translation"] == false:
			status = imageStatusNotNeeded
		default:
			status = imageStatusOriginalOnly
		}
	}

	localized := Obj(task["localized"])
	original := Obj(task["original"])
	dimensions := Obj(task["dimensions"])
	widthValue := dimensions["width"]
	if widthValue == nil {
		widthValue = task["width"]
	}
	heightValue := dimensions["height"]
	if heightValue == nil {
		heightValue = task["height"]
	}
	width := imageNumberOrZero(widthValue)
	height := imageNumberOrZero(heightValue)
	localizedPathValue := nullableString(localizedPath)
	originalPathValue := nullableString(originalPath)
	localizedURL := any(nil)
	if status == imageStatusLocalized {
		localizedURL = builder.mediaURL(localizedPath)
	}
	localizedFile := any(nil)
	if localizedPath != "" {
		localizedFile = path.Base(localizedPath)
	}
	localizedSHA := nullableLowerSHA(localized["sha256"])
	originalSHA := nullableLowerSHA(original["sha256"])
	imageLayout := "unprepared"
	if Str(task["image_layout"]) == "complete" {
		imageLayout = "complete"
	}
	thumbnailParentValue := nullableString(truthyString(task["thumbnail_parent"]))

	row := Object{
		"task_id":            taskID,
		"bundle":             bundle,
		"kind":               truthyStringDefault(task["kind"], "ui_texture"),
		"category":           category,
		"category_name":      categoryName,
		"width":              width,
		"height":             height,
		"status":             status,
		"localized_path":     localizedPathValue,
		"localized_url":      localizedURL,
		"localized_file":     localizedFile,
		"localized_sha256":   localizedSHA,
		"original_path":      originalPathValue,
		"original_url":       nil,
		"original_sha256":    originalSHA,
		"original_published": false,
		"has_localized":      status == imageStatusLocalized,
		"image_layout":       imageLayout,
		"review_status":      truthyString(task["review_status"]),
		"thumbnail_parent":   thumbnailParentValue,
	}
	if Truth(task["original_issue"]) {
		row["original_issue"] = Str(task["original_issue"])
	}
	builder.normalized[taskID] = row
	if originalPath != "" {
		canonical := canonicalOriginalPath(originalPath)
		builder.byOriginalPath[canonical] = append(builder.byOriginalPath[canonical], row)
	}
	return row
}

func (builder *imageIndexBuilder) mediaURL(imagePath string) string {
	if imagePath == "" {
		return ""
	}
	parts := strings.Split(strings.TrimPrefix(imagePath, "images/"), "/")
	for index, part := range parts {
		parts[index] = encodeURIComponent(part)
	}
	prefix := "media/"
	if builder.mediaBase != "" {
		prefix = builder.mediaBase + "/media/"
	}
	return prefix + strings.Join(parts, "/")
}

func (builder *imageIndexBuilder) loadPublishedCompleteCatalog() error {
	if builder.opts.AssetsRoot == "" {
		return nil
	}
	manifestPath := filepath.Join(builder.opts.AssetsRoot, "manifests", "image-originals.manifest.json")
	if _, err := os.Stat(manifestPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	value, err := ReadJSON(manifestPath)
	if err != nil {
		return err
	}
	catalog := Obj(value)
	images, imagesOK := primitiveAnySlice(catalog["images"])
	if !jsonNumberEquals(catalog["schema_version"], 1) ||
		Str(catalog["kind"]) != "source-complete-originals" || !imagesOK {
		return fmt.Errorf("完整原图目录格式不正确")
	}
	for _, raw := range images {
		task := Obj(raw)
		original := Obj(task["original"])
		imagePath := Str(original["relative_path"])
		dimensions := Obj(task["dimensions"])
		width, widthOK := safeInteger(dimensions["width"])
		height, heightOK := safeInteger(dimensions["height"])
		bundle, bundleOK := task["bundle"].(string)
		taskID, idOK := task["task_id"].(string)
		if Str(task["image_layout"]) != "complete" ||
			Str(task["status"]) != imageStatusOriginalOnly ||
			Truth(task["localized"]) ||
			!validImagePath(imagePath, "original") ||
			!imageSHA256Pattern.MatchString(Str(original["sha256"])) ||
			!bundleOK || !strings.HasSuffix(bundle, ".unity3d") ||
			!idOK || !strings.HasPrefix(taskID, bundle+":") ||
			!widthOK || !heightOK || !imagePixelAreaOK(width, height) {
			return fmt.Errorf("完整原图记录不合法：%s", firstNonEmptyString(taskID, imagePath))
		}
		if _, ok := builder.files[imagePath]; !ok {
			return fmt.Errorf("完整原图文件尚未发布：%s", imagePath)
		}
		if _, exists := builder.normalized[taskID]; exists {
			return fmt.Errorf("完整原图任务重复：%s", taskID)
		}
		builder.normalizeImageTask(task)
	}
	for _, raw := range Arr(catalog["unresolved"]) {
		entry := Obj(raw)
		reason := Str(entry["reason"])
		if strings.Contains(reason, "complete-image grouping") {
			builder.originalIssues[Str(entry["bundle"])] = "该资源包含额外图层，尚待确认完整图布局"
		} else {
			builder.originalIssues[Str(entry["bundle"])] = "原图提取失败，等待处理"
		}
	}
	appendImageNote(builder.notes, fmt.Sprintf("images: 已发布 %d 张未汉化完整原图", len(images)))
	return nil
}

func (builder *imageIndexBuilder) hydrateFileFacts() error {
	paths := make([]string, 0, len(builder.files))
	for imagePath := range builder.files {
		paths = append(paths, imagePath)
	}
	sort.Strings(paths)
	now := time.Now()
	for _, imagePath := range paths {
		full := builder.files[imagePath]
		if !validImagePath(imagePath, "original") {
			continue
		}
		canonical := canonicalOriginalPath(imagePath)
		if strings.HasPrefix(imagePath, "images/original/complete/") &&
			len(builder.byOriginalPath[canonical]) == 0 {
			continue
		}
		filename := path.Base(imagePath)
		textureID := ""
		if match := imageTextureIDPattern.FindStringSubmatch(filename); len(match) == 2 {
			textureID = match[1]
		}
		bundleBase := strings.TrimSuffix(path.Base(path.Dir(imagePath)), ".unity3d")
		bundleBase = imageUnity3D.ReplaceAllString(path.Base(path.Dir(imagePath)), "")
		matching := append([]Object(nil), builder.byOriginalPath[canonical]...)
		if len(matching) == 0 && textureID != "" {
			if row, ok := builder.normalized[bundleBase+".unity3d:"+textureID]; ok {
				matching = []Object{row}
			}
		}

		sha, header, err := builder.imageFileDigest(imagePath, full, now)
		if err != nil {
			return err
		}
		if len(matching) == 0 {
			rowID := "original:" + canonical
			if textureID != "" {
				rowID = bundleBase + ".unity3d:" + textureID
			}
			row := builder.normalizeImageTask(Object{
				"task_id": rowID,
				"bundle":  bundleBase + ".unity3d",
				"original": Object{
					"relative_path": imagePath,
					"sha256":        sha,
				},
				"status": imageStatusPending,
			})
			if row != nil {
				matching = []Object{row}
			}
		}
		for _, row := range matching {
			if existing := Str(row["original_sha256"]); existing != "" && existing != sha {
				return fmt.Errorf("图片原图哈希不一致：%s", imagePath)
			}
			row["original_path"] = imagePath
			row["original_url"] = builder.mediaURL(imagePath)
			row["original_published"] = true
			row["original_sha256"] = sha
			if !Truth(row["width"]) && strings.EqualFold(path.Ext(imagePath), ".png") &&
				len(header) >= 24 && isPNGHeader(header) {
				row["width"] = float64(binary.BigEndian.Uint32(header[16:20]))
				row["height"] = float64(binary.BigEndian.Uint32(header[20:24]))
			}
		}
	}
	return nil
}

func (builder *imageIndexBuilder) imageFileDigest(imagePath, full string, now time.Time) (string, []byte, error) {
	if builder.completePaths[imagePath] {
		info, err := os.Stat(full)
		if err != nil {
			return "", nil, err
		}
		mtimeMS := float64(info.ModTime().UnixNano()) / 1e6
		if cached, ok := builder.hashCache[imagePath]; ok &&
			cached.Size == info.Size() &&
			cached.MtimeMS == mtimeMS &&
			cached.MtimeMS < float64(now.Add(-2*time.Second).UnixNano())/1e6 &&
			cached.SHA != "" {
			if header, err := hex.DecodeString(cached.HeaderHex); err == nil {
				return cached.SHA, header, nil
			}
		}
		sha, header, err := hashImageFile(full)
		if err != nil {
			return "", nil, err
		}
		builder.hashCache[imagePath] = imageHashCacheEntry{
			Size: info.Size(), MtimeMS: mtimeMS, SHA: sha, HeaderHex: hex.EncodeToString(header),
		}
		builder.hashCacheDirty = true
		return sha, header, nil
	}
	return hashImageFile(full)
}

func (builder *imageIndexBuilder) loadHashCache() {
	raw, err := os.ReadFile(builder.hashCachePath)
	if err != nil {
		return
	}
	var cache map[string]imageHashCacheEntry
	if json.Unmarshal(raw, &cache) == nil && cache != nil {
		builder.hashCache = cache
	}
}

func (builder *imageIndexBuilder) saveHashCache() {
	if !builder.hashCacheDirty || builder.hashCachePath == "" {
		return
	}
	if raw, err := json.Marshal(builder.hashCache); err == nil {
		_ = os.WriteFile(builder.hashCachePath, raw, 0o644)
	}
}

func (builder *imageIndexBuilder) loadCoverageInventory() error {
	if builder.opts.AssetsRoot == "" {
		return nil
	}
	coveragePath := filepath.Join(builder.opts.AssetsRoot, "manifests", "localization-coverage.json")
	if _, err := os.Stat(coveragePath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	value, err := ReadJSON(coveragePath)
	if err != nil {
		return err
	}
	coverage := Obj(value)
	images := Obj(coverage["images"])
	familiesValue, ok := images["families"]
	if !ok || familiesValue == nil {
		return nil
	}
	families := Obj(familiesValue)
	knownBundles := map[string]bool{}
	for _, row := range builder.normalized {
		knownBundles[Str(row["bundle"])] = true
	}
	familyNames := make([]string, 0, len(families))
	for family := range families {
		familyNames = append(familyNames, family)
	}
	sort.Strings(familyNames)
	for _, family := range familyNames {
		inventory := Obj(families[family])
		for _, rawBundle := range Arr(inventory["missing_reviewed_bundles"]) {
			bundle, ok := rawBundle.(string)
			if !ok || !strings.HasSuffix(bundle, ".unity3d") || knownBundles[bundle] {
				continue
			}
			knownBundles[bundle] = true
			parent := thumbnailParent(bundle)
			kind := "bundle_inventory"
			status := imageStatusPending
			if parent != "" {
				kind = "bundle_thumbnail"
				status = imageStatusDerived
			}
			task := Object{
				"task_id":          bundle + ":inventory",
				"bundle":           bundle,
				"kind":             kind,
				"category":         imageFamilyCategoryOrOther(family),
				"status":           status,
				"review_status":    "not_reviewed",
				"thumbnail_parent": nullableString(parent),
			}
			if issue := builder.originalIssues[bundle]; issue != "" {
				task["original_issue"] = issue
			}
			builder.normalizeImageTask(task)
		}
	}
	return nil
}

func applyImageCompositions(rows []Object) error {
	recipes, err := imageCompositionSources()
	if err != nil {
		return err
	}
	for _, row := range rows {
		if Str(row["image_layout"]) == "complete" {
			continue
		}
		recipe, ok := recipes[Str(row["original_sha256"])]
		if !ok {
			continue
		}
		size, err := compositionSize(Obj(recipe)["size"])
		if err != nil {
			return err
		}
		row["composition"] = Clone(recipe)
		row["image_layout"] = "composed"
		row["texture_width"] = row["width"]
		row["texture_height"] = row["height"]
		row["width"] = float64(size[0])
		row["height"] = float64(size[1])
	}
	return nil
}

func imageCompositionSources() (Object, error) {
	imageCompositionsOnce.Do(func() {
		value, err := SharedJSON("image-compositions.json")
		if err != nil {
			imageCompositionsErr = err
			return
		}
		imageCompositions = Obj(Obj(value)["sources"])
		if len(imageCompositions) == 0 {
			imageCompositionsErr = fmt.Errorf("image compositions have no sources")
			return
		}
		keys := sortedObjectKeys(imageCompositions)
		for _, key := range keys {
			if !imageSHA256Pattern.MatchString(key) {
				imageCompositionsErr = fmt.Errorf("invalid image composition source hash: %s", key)
				return
			}
			if err := ValidateComposition(Obj(imageCompositions[key])); err != nil {
				imageCompositionsErr = fmt.Errorf("invalid image composition %s: %w", key, err)
				return
			}
		}
	})
	return imageCompositions, imageCompositionsErr
}

var compositionTransforms = map[string]bool{
	"identity": true, "rotate90": true, "rotate180": true, "rotate270": true,
	"rotate_ccw90": true, "rotate_cw90": true, "flip_h": true, "flip_v": true,
}

// ValidateComposition checks the source-bound sprite composition recipe.
func ValidateComposition(recipe Object) error {
	sourceSize, err := compositionSize(recipe["source_size"])
	if err != nil {
		return fmt.Errorf("图片拼接布局缺少合法尺寸或片段")
	}
	targetSize, err := compositionSize(recipe["size"])
	if err != nil {
		return fmt.Errorf("图片拼接布局缺少合法尺寸或片段")
	}
	regions, ok := primitiveAnySlice(recipe["regions"])
	if !ok || len(regions) == 0 {
		return fmt.Errorf("图片拼接布局缺少合法尺寸或片段")
	}
	boxes := make([][4]int64, 0, len(regions))
	for _, raw := range regions {
		region := Obj(raw)
		rect, rectOK := integerQuad(region["rect"])
		box, boxOK := integerQuad(region["canvas_box"])
		transform := Str(region["transform"])
		if !rectOK || !boxOK || !compositionTransforms[transform] {
			return fmt.Errorf("图片拼接片段或变换非法")
		}
		x, y, width, height := rect[0], rect[1], rect[2], rect[3]
		left, top, right, bottom := box[0], box[1], box[2], box[3]
		swapped := transform == "rotate90" || transform == "rotate270" ||
			transform == "rotate_ccw90" || transform == "rotate_cw90"
		expectedWidth, expectedHeight := width, height
		if swapped {
			expectedWidth, expectedHeight = height, width
		}
		if x < 0 || y < 0 || width <= 0 || height <= 0 ||
			x+width > sourceSize[0] || y+height > sourceSize[1] ||
			left < 0 || top < 0 || right > targetSize[0] || bottom > targetSize[1] ||
			right-left != expectedWidth || bottom-top != expectedHeight {
			return fmt.Errorf("图片拼接片段越界或旋转尺寸不一致")
		}
		for _, prior := range boxes {
			if left < prior[2] && right > prior[0] && top < prior[3] && bottom > prior[1] {
				return fmt.Errorf("图片拼接目标片段重叠")
			}
		}
		boxes = append(boxes, box)
	}
	return nil
}

func compositionSize(value any) ([2]int64, error) {
	values, ok := primitiveAnySlice(value)
	if !ok || len(values) != 2 {
		return [2]int64{}, fmt.Errorf("invalid size")
	}
	width, okWidth := safeInteger(values[0])
	height, okHeight := safeInteger(values[1])
	if !okWidth || !okHeight || !imagePixelAreaOK(width, height) {
		return [2]int64{}, fmt.Errorf("invalid size")
	}
	return [2]int64{width, height}, nil
}

func integerQuad(value any) ([4]int64, bool) {
	values, ok := primitiveAnySlice(value)
	if !ok || len(values) != 4 {
		return [4]int64{}, false
	}
	var result [4]int64
	for i := range values {
		number, ok := safeInteger(values[i])
		if !ok {
			return result, false
		}
		result[i] = number
	}
	return result, true
}

func (builder *imageIndexBuilder) loadAndApplyReviews(rows []Object) error {
	document := Object{"schema_version": 1, "decisions": Object{}}
	if builder.opts.AssetsRoot != "" {
		reviewPath := filepath.Join(builder.opts.AssetsRoot, "manifests", "image-review-decisions.json")
		if _, err := os.Stat(reviewPath); err == nil {
			value, err := ReadJSON(reviewPath)
			if err != nil {
				return err
			}
			document = Obj(value)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if err := ValidateImageReviews(document); err != nil {
		return err
	}
	decisions := Obj(document["decisions"])
	for _, row := range rows {
		if value, ok := row["base_status"]; !ok || value == nil {
			row["base_status"] = row["status"]
		}
		row["status"] = row["base_status"]
		decision, exists := decisions[Str(row["task_id"])]
		if !exists {
			row["review_decision"] = nil
			continue
		}
		row["review_decision"] = decision
		decisionObject := Obj(decision)
		if !Truth(row["has_localized"]) &&
			Str(row["base_status"]) != imageStatusDerived &&
			Str(decisionObject["source_sha256"]) == Str(row["original_sha256"]) {
			row["status"] = imageStatusNotNeeded
		}
	}
	return nil
}

// ValidateImageReviews validates manifests/image-review-decisions.json.
func ValidateImageReviews(document Object) error {
	if !jsonNumberEquals(document["schema_version"], 1) {
		return fmt.Errorf("图片标记文件格式不正确")
	}
	decisions, ok := document["decisions"].(map[string]any)
	if !ok || decisions == nil {
		return fmt.Errorf("图片标记文件格式不正确")
	}
	for id, raw := range decisions {
		decision := Obj(raw)
		if !strings.Contains(id, ".unity3d:") ||
			Str(decision["status"]) != imageStatusNotNeeded ||
			!imageSHA256Pattern.MatchString(Str(decision["source_sha256"])) ||
			!imageRevisionPattern.MatchString(Str(decision["revision"])) {
			return fmt.Errorf("图片标记记录不正确")
		}
	}
	return nil
}

func (builder *imageIndexBuilder) loadAndApplySubmissions(rows []Object) error {
	document := Object{"schema_version": 1, "submissions": Object{}}
	if builder.opts.AssetsRoot != "" {
		submissionPath := filepath.Join(builder.opts.AssetsRoot, "manifests", "image-submissions.json")
		if _, err := os.Stat(submissionPath); err == nil {
			value, err := ReadJSON(submissionPath)
			if err != nil {
				return err
			}
			document = Obj(value)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if err := ValidateImageSubmissions(document); err != nil {
		return err
	}
	submissions := Obj(document["submissions"])
	for _, row := range rows {
		raw, exists := submissions[Str(row["task_id"])]
		if !exists {
			row["submission_record"] = nil
			row["submission"] = nil
			row["submission_url"] = nil
			continue
		}
		item := Obj(raw)
		row["submission_record"] = item
		matches := Str(item["source_sha256"]) == Str(row["original_sha256"]) &&
			imageNumbersEqual(item["width"], row["width"]) &&
			imageNumbersEqual(item["height"], row["height"]) &&
			Str(row["status"]) != imageStatusDerived
		if !matches {
			row["submission"] = nil
			row["submission_url"] = nil
			continue
		}
		row["submission"] = item
		row["submission_url"] = builder.mediaURL(Str(item["path"]))
	}
	for _, row := range rows {
		if row["submission"] == nil {
			continue
		}
		item := Obj(row["submission"])
		raw, err := os.ReadFile(filepath.Join(builder.opts.AssetsRoot, filepath.FromSlash(Str(item["path"]))))
		if err != nil {
			return err
		}
		if err := ValidateSubmissionPNG(raw, row); err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != Str(item["candidate_sha256"]) {
			return fmt.Errorf("汉化投稿哈希不一致：%s", Str(row["task_id"]))
		}
	}
	return nil
}

// ValidateImageSubmissions validates manifests/image-submissions.json.
func ValidateImageSubmissions(document Object) error {
	if !jsonNumberEquals(document["schema_version"], 1) {
		return fmt.Errorf("图片投稿目录格式不正确")
	}
	submissions, ok := document["submissions"].(map[string]any)
	if !ok || submissions == nil {
		return fmt.Errorf("图片投稿目录格式不正确")
	}
	for id, raw := range submissions {
		item := Obj(raw)
		candidate := Str(item["candidate_sha256"])
		width, widthOK := safeInteger(item["width"])
		height, heightOK := safeInteger(item["height"])
		note, noteOK := item["note"].(string)
		submittedAt := Str(item["submitted_at"])
		if !strings.Contains(id, ".unity3d:") ||
			Str(item["status"]) != imageStatusPending ||
			!imageSHA256Pattern.MatchString(Str(item["source_sha256"])) ||
			!imageSHA256Pattern.MatchString(candidate) ||
			Str(item["path"]) != "images/submissions/"+candidate+".png" ||
			!widthOK || !heightOK || width <= 0 || height <= 0 ||
			!imagePixelAreaOK(width, height) ||
			!imageRevisionPattern.MatchString(Str(item["revision"])) ||
			!noteOK || utf16Length(note) > 1000 ||
			!validJavascriptDate(submittedAt) {
			return fmt.Errorf("图片投稿记录不正确")
		}
	}
	return nil
}

// ValidateSubmissionPNG checks the submission header, dimensions, chunk
// ordering, and APNG rejection before any file is published.
func ValidateSubmissionPNG(raw []byte, task Object) error {
	if len(raw) > maxSubmissionBytes {
		return fmt.Errorf("PNG 文件不能超过 12 MiB")
	}
	if len(raw) < 45 || !isPNGHeader(raw) {
		return fmt.Errorf("请选择完整的静态 PNG 图片")
	}
	if binary.BigEndian.Uint32(raw[8:12]) != 13 ||
		string(raw[12:16]) != "IHDR" {
		return fmt.Errorf("PNG 图片头不正确")
	}
	width := int64(binary.BigEndian.Uint32(raw[16:20]))
	height := int64(binary.BigEndian.Uint32(raw[20:24]))
	taskWidth, _ := safeInteger(task["width"])
	taskHeight, _ := safeInteger(task["height"])
	if !imagePixelAreaOK(width, height) ||
		width != taskWidth || height != taskHeight {
		return fmt.Errorf("请上传与完整原图相同尺寸的 PNG（%d×%d），当前为 %d×%d",
			taskWidth, taskHeight, width, height)
	}
	imageData := false
	for offset := 8; offset+12 <= len(raw); {
		length := int64(binary.BigEndian.Uint32(raw[offset : offset+4]))
		kind := string(raw[offset+4 : offset+8])
		end := int64(offset) + length + 12
		if end > int64(len(raw)) || kind == "acTL" {
			return fmt.Errorf("不支持损坏或带动画的 PNG")
		}
		if kind == "IDAT" {
			imageData = true
		}
		if kind == "IEND" {
			if length == 0 && end == int64(len(raw)) && imageData {
				return nil
			}
			break
		}
		offset = int(end)
	}
	return fmt.Errorf("PNG 文件不完整")
}

// CopyImageMedia copies only media explicitly referenced by the generated
// image index. Complete originals may live in their own content-addressed root.
func CopyImageMedia(assetsRoot string, images Object, mediaRoot, completeOriginalsRoot string) (int, error) {
	if assetsRoot == "" || mediaRoot == "" {
		return 0, fmt.Errorf("图片媒体复制缺少资源目录或媒体目录")
	}
	sourceRoot, err := realPath(assetsRoot)
	if err != nil {
		return 0, err
	}
	allowedExternal := ""
	externalResolved := false
	targets := map[string]string{}
	for _, task := range Rows(images["tasks"]) {
		for _, side := range []string{"original", "localized", "submission"} {
			if !Truth(task[side+"_url"]) {
				continue
			}
			var imagePath string
			pathSide := side
			if side == "submission" {
				pathSide = "submissions"
				imagePath = Str(Obj(task["submission"])["path"])
			} else {
				imagePath = Str(task[side+"_path"])
			}
			if !validImagePath(imagePath, pathSide) {
				return 0, fmt.Errorf("非法图片路径：%s", imagePath)
			}
			external := allowedExternal != "" && strings.HasPrefix(imagePath, "images/original/complete/")
			if completeOriginalsRoot != "" &&
				strings.HasPrefix(imagePath, "images/original/complete/") &&
				!externalResolved {
				allowedExternal, err = realPath(completeOriginalsRoot)
				if err != nil {
					return 0, err
				}
				externalResolved = true
				external = true
			}
			allowedRoot := sourceRoot
			if external {
				allowedRoot = allowedExternal
				if imagePath != "images/original/complete/"+path.Base(imagePath) {
					return 0, fmt.Errorf("完整原图路径不合法：%s", imagePath)
				}
			}
			sourceCandidate := filepath.Join(sourceRoot, filepath.FromSlash(imagePath))
			if external {
				sourceCandidate = filepath.Join(allowedExternal, path.Base(imagePath))
			}
			source, err := realPath(sourceCandidate)
			if err != nil {
				return 0, err
			}
			if !isWithin(allowedRoot, source) {
				return 0, fmt.Errorf("图片来源不在资源目录内：%s", imagePath)
			}
			info, err := os.Stat(source)
			if err != nil {
				return 0, err
			}
			if !info.Mode().IsRegular() {
				return 0, fmt.Errorf("图片来源不在资源目录内：%s", imagePath)
			}
			targets[imagePath] = source
		}
	}
	keys := make([]string, 0, len(targets))
	for imagePath := range targets {
		keys = append(keys, imagePath)
	}
	sort.Strings(keys)
	for _, imagePath := range keys {
		destination := filepath.Join(mediaRoot, filepath.FromSlash(strings.TrimPrefix(imagePath, "images/")))
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return 0, err
		}
		source, err := os.Open(targets[imagePath])
		if err != nil {
			return 0, err
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			source.Close()
			return 0, err
		}
		_, copyErr := io.Copy(output, source)
		closeOutErr := output.Close()
		closeInErr := source.Close()
		if copyErr != nil {
			return 0, copyErr
		}
		if closeOutErr != nil {
			return 0, closeOutErr
		}
		if closeInErr != nil {
			return 0, closeInErr
		}
	}
	return len(targets), nil
}

// ThumbnailParent applies the upstream thumbnail naming rules.
func ThumbnailParent(bundle string) string {
	name := bundle
	patterns := []struct {
		re     *regexp.Regexp
		prefix string
	}{
		{regexp.MustCompile(`^(ex4c\d{5})_thumb\.unity3d$`), ""},
		{regexp.MustCompile(`^(exwb\d+)_thumb\.unity3d$`), ""},
		{regexp.MustCompile(`^(hitokoma_\d+)_thumb\.unity3d$`), ""},
		{regexp.MustCompile(`^(blog\d+)_thumb\.unity3d$`), ""},
		{regexp.MustCompile(`^(titlebg_[a-z0-9_]+)_thumb\.unity3d$`), ""},
		{regexp.MustCompile(`^(event_\d+(?:_\d+)?_info)_thumb\.unity3d$`), ""},
	}
	for _, pattern := range patterns {
		if match := pattern.re.FindStringSubmatch(name); len(match) == 2 {
			return match[1] + ".unity3d"
		}
	}
	return ""
}

func thumbnailParent(bundle string) string {
	return ThumbnailParent(bundle)
}

// ImageStatus resolves submission and compatibility status exactly like the
// browser-side index helper.
func ImageStatus(task Object) string {
	if Truth(task["submission"]) && !Truth(task["has_localized"]) {
		return imageStatusPending
	}
	status := Str(task["status"])
	if _, ok := imageStatusNames[status]; ok {
		return status
	}
	if Truth(task["has_localized"]) {
		return imageStatusLocalized
	}
	return imageStatusOriginalOnly
}

func imageStatus(task Object) string {
	return ImageStatus(task)
}

// ImageSrc returns the published URL for the requested image side. The
// default side is localized, matching the browser helper.
func ImageSrc(task Object, sides ...string) string {
	side := "localized"
	if len(sides) > 0 && sides[0] != "" {
		side = sides[0]
	}
	switch side {
	case "original":
		return truthyString(task["original_url"])
	case "submission":
		return truthyString(task["submission_url"])
	default:
		if value := truthyString(task["localized_url"]); value != "" {
			return value
		}
		return truthyString(task["submission_url"])
	}
}

// OriginalReference preserves the source locator even when the original file
// has not been published.
func OriginalReference(task Object) Object {
	imagePath := truthyString(task["original_path"])
	sha := truthyString(task["original_sha256"])
	if imagePath == "" && sha == "" {
		return nil
	}
	return Object{
		"path":      nullableString(imagePath),
		"sha":       nullableString(sha),
		"published": Truth(task["original_published"]),
	}
}

// ImageDisplayReady reports whether a side has a complete image or a validated
// composition recipe.
func ImageDisplayReady(task Object, sides ...string) bool {
	side := "localized"
	if len(sides) > 0 {
		side = sides[0]
	}
	if side == "submission" ||
		(side == "localized" && !Truth(task["localized_url"]) && Truth(task["submission_url"])) {
		return Truth(task["submission"]) && Truth(task["submission_url"])
	}
	return Truth(task[side+"_url"]) &&
		(Truth(task["composition"]) || Str(task["image_layout"]) == "complete")
}

// FilterImageTasks mirrors the browser-side image filtering and stable sort.
func FilterImageTasks(tasks []Object, options Object) []Object {
	category := truthyStringDefault(options["category"], "all")
	status := truthyStringDefault(options["status"], "all")
	original := truthyStringDefault(options["original"], "all")
	sortMode := truthyStringDefault(options["sort"], "default")
	words := strings.Fields(strings.ToLower(Str(options["keyword"])))
	rows := make([]Object, 0, len(tasks))
	for _, task := range tasks {
		if category != "all" && Str(task["category"]) != category {
			continue
		}
		taskStatus := ImageStatus(task)
		switch status {
		case "all":
		case "submitted":
			if !Truth(task["submission"]) {
				continue
			}
		case "unlocalized":
			if taskStatus != imageStatusOriginalOnly && taskStatus != imageStatusPending {
				continue
			}
		default:
			if taskStatus != status {
				continue
			}
		}
		if original == "available" && !ImageDisplayReady(task, "original") {
			continue
		}
		if original == "missing" && ImageDisplayReady(task, "original") {
			continue
		}
		text := strings.ToLower(imageFilterText(task, taskStatus))
		matches := true
		for _, word := range words {
			if !strings.Contains(text, word) {
				matches = false
				break
			}
		}
		if matches {
			rows = append(rows, task)
		}
	}
	comparator := collate.New(language.English, collate.Numeric)
	byName := func(a, b Object) int {
		return comparator.CompareString(Str(a["task_id"]), Str(b["task_id"]))
	}
	switch sortMode {
	case "size":
		sort.SliceStable(rows, func(i, j int) bool {
			areaI := Num(rows[i]["width"]) * Num(rows[i]["height"])
			areaJ := Num(rows[j]["width"]) * Num(rows[j]["height"])
			if areaI != areaJ {
				return areaI > areaJ
			}
			return byName(rows[i], rows[j]) < 0
		})
	case "name":
		sort.SliceStable(rows, func(i, j int) bool {
			return byName(rows[i], rows[j]) < 0
		})
	default:
		order := map[string]int{
			imageStatusOriginalOnly: 0,
			imageStatusPending:      1,
			imageStatusDerived:      2,
			imageStatusLocalized:    3,
			imageStatusNotNeeded:    4,
		}
		sort.SliceStable(rows, func(i, j int) bool {
			left, right := order[ImageStatus(rows[i])], order[ImageStatus(rows[j])]
			if left != right {
				return left < right
			}
			return byName(rows[i], rows[j]) < 0
		})
	}
	return rows
}

func imageFilterText(task Object, status string) string {
	values := []string{
		Str(task["task_id"]), Str(task["bundle"]), Str(task["kind"]), Str(task["category_name"]),
		Str(task["original_path"]), Str(task["localized_path"]), Str(task["thumbnail_parent"]),
	}
	if Truth(task["submission"]) {
		values = append(values, "汉化投稿 待审核")
	}
	if name := imageStatusNames[status]; name != "" {
		values = append(values, name)
	}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	return strings.Join(result, "\n")
}

func detectImageCategory(bundle string) string {
	value := strings.ToLower(bundle)
	switch {
	case strings.HasPrefix(value, "ex4c"):
		return "comic"
	case strings.HasPrefix(value, "exwb"):
		return "whiteboard"
	case strings.HasPrefix(value, "hitokoma"):
		return "hitokoma"
	case strings.Contains(value, "stamp"):
		return "stamp"
	case strings.HasPrefix(value, "title") || imageThumbnailTitle.MatchString(value):
		return "title"
	case strings.Contains(value, "tutorial") || strings.HasPrefix(value, "specialeventinfo"):
		return "tutorial"
	case strings.HasPrefix(value, "costume") || strings.Contains(value, "salesinfo"):
		return "costume"
	case strings.HasPrefix(value, "event"):
		return "event"
	default:
		return ""
	}
}

func validImagePath(value, side string) bool {
	imagePath := Str(value)
	if !strings.HasPrefix(imagePath, "images/"+side+"/") {
		return false
	}
	for _, r := range imagePath {
		if r == '\\' || r == '?' || r == '#' || r == '%' || (r >= 0 && r <= 0x1f) {
			return false
		}
	}
	for _, part := range strings.Split(imagePath, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return imageExtensionPattern.MatchString(imagePath)
}

func canonicalOriginalPath(value string) string {
	const legacy = "images/original/original/"
	if strings.HasPrefix(value, legacy) {
		return "images/original/" + strings.TrimPrefix(value, legacy)
	}
	return value
}

func walkImageFiles(root string) ([]imageFile, error) {
	if _, err := os.Stat(root); err != nil {
		if os.IsNotExist(err) {
			return []imageFile{}, nil
		}
		return nil, err
	}
	files := []imageFile{}
	err := filepath.WalkDir(root, func(full string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" && full != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !imageExtensionPattern.MatchString(entry.Name()) {
			return nil
		}
		relative, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		files = append(files, imageFile{rel: filepath.ToSlash(relative), full: full})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	return files, nil
}

func hashImageFile(filename string) (string, []byte, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()
	hasher := sha256.New()
	header := make([]byte, 0, 24)
	buffer := make([]byte, 64*1024)
	for {
		count, readErr := file.Read(buffer)
		if count > 0 {
			remaining := 24 - len(header)
			if remaining > 0 {
				take := count
				if take > remaining {
					take = remaining
				}
				header = append(header, buffer[:take]...)
			}
			_, _ = hasher.Write(buffer[:count])
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", nil, readErr
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), header, nil
}

func isPNGHeader(raw []byte) bool {
	signature := []byte{137, 80, 78, 71, 13, 10, 26, 10}
	return len(raw) >= len(signature) && string(raw[:len(signature)]) == string(signature)
}

func encodeURIComponent(value string) string {
	const hexDigits = "0123456789ABCDEF"
	var output strings.Builder
	for _, b := range []byte(value) {
		if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') ||
			(b >= '0' && b <= '9') ||
			strings.ContainsRune("-_.!~*'()", rune(b)) {
			output.WriteByte(b)
			continue
		}
		output.WriteByte('%')
		output.WriteByte(hexDigits[b>>4])
		output.WriteByte(hexDigits[b&0x0f])
	}
	return output.String()
}

func appendImageWarning(target *[]string, message string) {
	*target = append(*target, message)
}

func appendImageNote(target *[]string, message string) {
	*target = append(*target, message)
}

func truthyString(value any) string {
	if !Truth(value) {
		return ""
	}
	return Str(value)
}

func truthyStringDefault(value any, fallback string) string {
	if result := truthyString(value); result != "" {
		return result
	}
	return fallback
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableLowerSHA(value any) any {
	if !Truth(value) {
		return nil
	}
	text := strings.ToLower(strings.TrimSpace(Str(value)))
	if text == "" {
		return nil
	}
	return text
}

func imageNumberOrZero(value any) float64 {
	number := Num(value)
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0
	}
	return number
}

func imageNumbersEqual(left, right any) bool {
	leftNumber, rightNumber := Num(left), Num(right)
	return !math.IsNaN(leftNumber) && !math.IsNaN(rightNumber) && leftNumber == rightNumber
}

func imageFamilyCategoryOrOther(family string) string {
	if category := imageFamilyCategory[family]; category != "" {
		return category
	}
	return "other"
}

func stringValues(value any) []string {
	values, ok := primitiveAnySlice(value)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(values))
	for _, item := range values {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func jsonNumberEquals(value any, expected int64) bool {
	switch number := value.(type) {
	case int:
		return int64(number) == expected
	case int64:
		return number == expected
	case float64:
		return number == float64(expected)
	case json.Number:
		parsed, err := strconv.ParseFloat(string(number), 64)
		return err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) && parsed == float64(expected)
	default:
		return false
	}
}

func safeInteger(value any) (int64, bool) {
	switch number := value.(type) {
	case int:
		if int64(number) < -9_007_199_254_740_991 || int64(number) > 9_007_199_254_740_991 {
			return 0, false
		}
		return int64(number), true
	case int64:
		if number >= -9_007_199_254_740_991 && number <= 9_007_199_254_740_991 {
			return number, true
		}
		return 0, false
	case float64:
		if math.Trunc(number) != number || math.Abs(number) > 9_007_199_254_740_991 {
			return 0, false
		}
		return int64(number), true
	case json.Number:
		parsed, err := strconv.ParseFloat(string(number), 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) ||
			math.Trunc(parsed) != parsed || math.Abs(parsed) > 9_007_199_254_740_991 {
			return 0, false
		}
		return int64(parsed), true
	default:
		return 0, false
	}
}

func imagePixelAreaOK(width, height int64) bool {
	if width <= 0 || height <= 0 || width > maxImagePixels || height > maxImagePixels {
		return false
	}
	return width <= maxImagePixels/height
}

func utf16Length(value string) int {
	return len(utf16.Encode([]rune(value)))
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
