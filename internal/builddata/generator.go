package builddata

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	schemaVersion            = 1
	defaultPortalRepo        = "kohakunamori/MLTDTranslationPortal"
	assetsResourceManifest   = "manifests/portal-resource-manifest.json"
	clientItemsManifest      = "manifests/bottom-bar.manifest.json"
	imageManifest            = "manifests/images.manifest.json"
	searchChunkSize          = 5000
	defaultGeneratedAtLayout = "2006-01-02T15:04:05Z"
)

type orderedRowGroups struct {
	order []string
	rows  map[string][]sourceRow
}

func newOrderedRowGroups() *orderedRowGroups {
	return &orderedRowGroups{rows: make(map[string][]sourceRow)}
}

func (g *orderedRowGroups) add(bundle string, row Object) {
	if _, ok := g.rows[bundle]; !ok {
		g.order = append(g.order, bundle)
	}
	g.rows[bundle] = append(g.rows[bundle], packSourceRow(row))
}

func (g *orderedRowGroups) addRows(bundle string, rows ...Object) {
	for _, row := range rows {
		g.add(bundle, row)
	}
}

type dedupeStats struct {
	dropped           int
	upgraded          int
	droppedByCategory map[string]int
}

type warningCounter struct {
	count  int
	format func(int) string
	target *[]string
}

func newWarningCounter(target *[]string, format func(int) string) *warningCounter {
	return &warningCounter{format: format, target: target}
}

func (c *warningCounter) add() { c.count++ }

func (c *warningCounter) flush() {
	if c.count > 0 {
		*c.target = append(*c.target, c.format(c.count))
	}
}

type categoryAggregate struct {
	bundles    int
	files      int
	total      int
	translated int
	notNeeded  int
}

type domainAggregate struct {
	total      int
	translated int
	notNeeded  int
}

type groupOptions struct {
	channel       string
	repo          string
	ref           string
	assetVersion  string
	clientVersion string
	maxRows       int
	resolveSong   SongResolver
	categoryRules Object
	categoryOrder []string
}

// Build collects the deterministic tree for existing in-process callers.
func Build(input Settings) (*Output, error) {
	files := collectingSink{}
	output, err := BuildToSink(input, files)
	if err != nil {
		return nil, err
	}
	output.Files = files
	return output, nil
}

// BuildToSink uses the same transformation while releasing rendered bytes
// after each sink call. Production publication and comparison use this path.
func BuildToSink(input Settings, sink DocumentSink) (*Output, error) {
	if sink == nil {
		return nil, fmt.Errorf("output sink is nil")
	}
	settings := applySettingsDefaults(input)
	if err := ValidateSettings(settings); err != nil {
		return nil, err
	}
	if settings.AssetsRoot == "" && settings.ClientRoot == "" && settings.ImageTasks == "" {
		return nil, buildErrorf("至少需要 --assets-root / --client-root / --image-tasks 之一")
	}

	meta, err := NewMetadata()
	if err != nil {
		return nil, err
	}

	warnings := make([]string, 0)
	notes := make([]string, 0)

	assetsManifest, err := optionalManifest(settings.AssetsRoot, &warnings, "assets")
	if err != nil {
		return nil, err
	}
	assetsRelease := objectOrNil(assetsManifest["release"])
	assetVersion := strings.TrimSpace(Str(assetsRelease["asset_version"]))
	assetsCommit := strings.TrimSpace(Str(assetsRelease["assets_commit"]))
	if assetsCommit == "" {
		assetsCommit = strings.TrimSpace(Str(Obj(assetsManifest["source"])["commit"]))
	}

	bundleCategory := manifestBundleCategories(assetsManifest)
	if settings.AssetsRoot != "" && len(bundleCategory) == 0 {
		warnings = append(warnings, "assets: 清单里没有 categories[].bundles，bundle→分类只能靠名字规则猜")
	}
	ruleMismatch := newWarningCounter(&warnings, func(n int) string {
		return fmt.Sprintf("assets: %d 个 bundle 的名字规则与清单分类不一致，以清单为准", n)
	})
	unknownBundle := newWarningCounter(&warnings, func(n int) string {
		return fmt.Sprintf("assets: %d 行的 bundle 既不在清单里、也判不出分类，已跳过", n)
	})
	ruleJudgedBundles := make(map[string]struct{})
	resolveCategory := func(bundle, itemKey, repoPath string) (string, bool) {
		base := stripSuffixFold(stripSuffixFold(bundle, ".unity3d"), ".json")
		fromManifest := bundleCategory[base]
		if fromManifest == "" {
			fromManifest = bundleCategory[bundle]
		}
		fromRule := meta.CategoryID(bundle, itemKey)
		if fromManifest != "" {
			if _, ok := Obj(meta.CategoryRules)[fromManifest]; !ok {
				return "", false
			}
			if fromRule != "" && fromRule != fromManifest {
				ruleMismatch.add()
			}
			return fromManifest, true
		}
		if fromRule == "" {
			unknownBundle.add()
			return "", false
		}
		if _, ok := Obj(meta.CategoryRules)[fromRule]; !ok {
			unknownBundle.add()
			return "", false
		}
		ruleJudgedBundles[base] = struct{}{}
		return fromRule, true
	}

	imagePayload, err := readImagePayload(settings, &warnings)
	if err != nil {
		return nil, err
	}

	bundles := make([]Bundle, 0)
	var assetsDedupe dedupeStats
	recoveredSongTitles := make(map[string]Object)
	if settings.AssetsRoot != "" {
		groups, dedupe, err := readRepoRows(
			settings.AssetsRoot,
			"assets",
			assetVersion,
			resolveCategory,
			meta,
			&warnings,
			&notes,
		)
		if err != nil {
			return nil, err
		}
		assetsDedupe = dedupe

		songDetails := settings.SongDetails
		if songDetails == nil {
			raw, err := SharedJSON("song-variants.json")
			if err != nil {
				return nil, fmt.Errorf("load shared song details: %w", err)
			}
			songDetails = Obj(raw)
		}
		knownSong, err := meta.NewSongResolver(songDetails)
		if err != nil {
			return nil, err
		}
		recoveredSongTitles = meta.recoverIgpSongTitles(groups.rows, knownSong)
		bundles = append(bundles, groupIntoFiles(groups, groupOptions{
			channel:       "assets",
			repo:          settings.AssetsRepo,
			ref:           settings.Ref,
			assetVersion:  assetVersion,
			maxRows:       effectiveMaxRows(settings),
			categoryRules: meta.CategoryRules,
			categoryOrder: meta.CategoryOrder,
			resolveSong: func(bundle string) Object {
				if song := knownSong(bundle); song != nil {
					return song
				}
				return recoveredSongTitles[bundle]
			},
		})...)
	}
	ruleMismatch.flush()
	unknownBundle.flush()
	if len(ruleJudgedBundles) > 0 {
		notes = append(notes, fmt.Sprintf(
			"assets: %d 个 bundle 不在清单 categories[].bundles 里（歌词 + 少量历史 bundle），分类按名字规则判定",
			len(ruleJudgedBundles),
		))
	}

	clientManifest, err := optionalManifest(settings.ClientRoot, &warnings, "client")
	if err != nil {
		return nil, err
	}
	clientRelease := objectOrNil(clientManifest["release"])
	clientVersion := strings.TrimSpace(Str(clientRelease["client_version"]))
	if settings.ClientRoot != "" {
		clientRows, err := readClientRows(settings.ClientRoot, &warnings)
		if err != nil {
			return nil, err
		}
		if len(clientRows) > 0 {
			groups := newOrderedRowGroups()
			groups.addRows(clientItemsManifest, clientRows...)
			bundles = append(bundles, groupIntoFiles(groups, groupOptions{
				channel:       "client",
				repo:          settings.ClientRepo,
				ref:           settings.Ref,
				clientVersion: clientVersion,
				maxRows:       effectiveMaxRows(settings),
				categoryRules: meta.CategoryRules,
				categoryOrder: meta.CategoryOrder,
			})...)
		}
	}

	meta.DecorateLibraryBundles(bundles)

	categoryCounts := make(map[string]*categoryAggregate, len(meta.CategoryOrder))
	assetsCategoryRows := make(map[string]int, len(meta.CategoryOrder))
	for _, category := range meta.CategoryOrder {
		categoryCounts[category] = &categoryAggregate{}
		assetsCategoryRows[category] = 0
	}
	domainCounts := make(map[string]*domainAggregate, len(meta.DomainOrder))
	for _, domain := range meta.DomainOrder {
		domainCounts[domain] = &domainAggregate{}
	}
	seenBundleKeys := make(map[string]struct{})
	total, translated, pending, untranslated, notNeeded := 0, 0, 0, 0, 0
	for _, bundle := range bundles {
		record := bundle.Record
		category := Str(record["category"])
		categoryBucket, ok := categoryCounts[category]
		if !ok {
			return nil, buildErrorf("未知分类 %s（bundle %s）", category, Str(record["bundle"]))
		}
		bundleKey := category + "\x00" + Str(record["bundle"])
		if _, seen := seenBundleKeys[bundleKey]; !seen {
			seenBundleKeys[bundleKey] = struct{}{}
			categoryBucket.bundles++
		}
		categoryBucket.files++
		rowTotal := Int(record["total"])
		rowTranslated := Int(record["translated"])
		rowNotNeeded := Int(record["not_needed"])
		categoryBucket.total += rowTotal
		categoryBucket.translated += rowTranslated
		categoryBucket.notNeeded += rowNotNeeded
		if Str(record["channel"]) == "assets" {
			assetsCategoryRows[category] += rowTotal
		}
		domain := Str(record["domain"])
		domainBucket, ok := domainCounts[domain]
		if !ok {
			domainBucket = &domainAggregate{}
			domainCounts[domain] = domainBucket
		}
		domainBucket.total += rowTotal
		domainBucket.translated += rowTranslated
		domainBucket.notNeeded += rowNotNeeded
		total += rowTotal
		translated += rowTranslated
		pending += Int(record["pending"])
		untranslated += Int(record["untranslated"])
		notNeeded += rowNotNeeded
	}

	imageIndex, err := BuildImageIndex(imagePayload, ImageOptions{
		AssetsRoot:            settings.AssetsRoot,
		CompleteOriginalsRoot: settings.CompleteOriginalsRoot,
		ImageBase:             settings.ImageBase,
		Warnings:              &warnings,
		Notes:                 &notes,
		Metadata:              meta,
	})
	if err != nil {
		return nil, err
	}
	if imageIndex == nil {
		imageIndex = Object{}
	}

	reconcileAssets(
		assetsManifest,
		assetsDedupe,
		assetsCategoryRows,
		categoryCounts,
		&warnings,
	)
	reconcileImages(imagePayload, imageIndex, &warnings)

	generatedAt, err := generatedAt(settings.GeneratedAt)
	if err != nil {
		return nil, err
	}

	lyrics := uniqueLyricRecords(bundles)
	missingTitles := make([]string, 0)
	missingDefaultSingers := make([]string, 0)
	for _, record := range lyrics {
		song := objectOrNil(record["song"])
		if song == nil {
			missingTitles = append(missingTitles, Str(record["bundle"]))
		}
		if len(Arr(song["default_singers"])) == 0 {
			missingDefaultSingers = append(missingDefaultSingers, Str(record["bundle"]))
		}
	}
	recoveredTitles := make([]string, 0, len(recoveredSongTitles))
	for bundle := range recoveredSongTitles {
		recoveredTitles = append(recoveredTitles, bundle)
	}
	sort.Strings(recoveredTitles)
	songMetadata := Object{
		"total":                   len(lyrics),
		"missing_titles":          missingTitles,
		"missing_default_singers": missingDefaultSingers,
		"recovered_titles":        recoveredTitles,
	}
	if len(missingTitles) > 0 {
		message := fmt.Sprintf(
			"歌词缺少曲名资料：%s；暂显示待确认，等待曲目资料同步",
			strings.Join(missingTitles, "、"),
		)
		if !settings.AllowIncompleteSongs {
			return nil, buildErrorf("%s", message)
		}
		warnings = append(warnings, message)
	}
	if len(missingDefaultSingers) > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"歌词缺少默认演唱资料：%s",
			strings.Join(missingDefaultSingers, "、"),
		))
	}

	portalCommit := settings.PortalCommit
	if portalCommit == "" {
		portalCommit = gitHeadOf(".")
	}
	portal := Object{
		"schema_version": schemaVersion,
		"song_metadata":  songMetadata,
		"discovery": Object{
			"library": "library/index.json",
			"search":  "search/index.json",
		},
		"generated_at": generatedAt,
		"image_base":   strings.TrimRight(settings.ImageBase, "/"),
		"sources": Object{
			"assets": Object{
				"repo":                  settings.AssetsRepo,
				"ref":                   settings.Ref,
				"commit":                assetsCommit,
				"head":                  gitHeadOf(settings.AssetsRoot),
				"manifest_generated_at": Str(assetsManifest["generated_at"]),
			},
			"client": Object{
				"repo":                  settings.ClientRepo,
				"ref":                   settings.Ref,
				"commit":                Str(clientRelease["client_resources_commit"]),
				"head":                  gitHeadOf(settings.ClientRoot),
				"manifest_generated_at": Str(clientManifest["generated_at"]),
			},
			"portal": Object{
				"repo":   defaultPortalRepo,
				"commit": portalCommit,
			},
		},
		"releases": Object{
			"assets": nullableRelease(assetsRelease, []string{
				"release_id", "asset_version", "status", "updated_at",
			}),
			"client": nullableRelease(clientRelease, []string{
				"release_id", "client_version", "abi", "status", "updated_at",
			}),
		},
		"totals": Object{
			"total":            total,
			"translated":       translated,
			"pending":          pending,
			"untranslated":     untranslated,
			"not_needed":       notNeeded,
			"bundles":          len(seenBundleKeys),
			"files":            len(bundles),
			"progress_percent": progressOf(translated, total-notNeeded),
		},
		"domains":          portalDomains(meta, domainCounts),
		"categories":       portalCategories(meta, categoryCounts),
		"image_categories": portalImageCategories(meta, imageIndex),
		"image_statuses":   Clone(Obj(imageIndex["statuses"])),
	}

	if err := putDocument(sink, "portal.json", portal); err != nil {
		return nil, err
	}

	catalogueEntries := buildCatalogueEntries(bundles)
	for _, category := range meta.CategoryOrder {
		rule := Obj(meta.CategoryRules)[category]
		categoryRows := make([]Object, 0)
		for _, entry := range catalogueEntries {
			if Str(entry["category"]) == category {
				categoryRows = append(categoryRows, entry)
			}
		}
		document := Object{
			"category":      category,
			"name":          Str(Obj(rule)["name"]),
			"domain":        Str(Obj(rule)["domain"]),
			"total_bundles": len(categoryRows),
			"bundles":       categoryRows,
		}
		if err := putDocument(sink, "catalogue/"+category+".json", document); err != nil {
			return nil, err
		}
	}

	if err := meta.emitLibrary(sink, catalogueEntries); err != nil {
		return nil, err
	}
	if err := meta.emitSearch(sink, bundles, catalogueEntries, searchChunkSize); err != nil {
		return nil, err
	}

	emitted := make(map[string]struct{}, len(bundles))
	for _, bundle := range bundles {
		record := bundle.Record
		file := Str(record["file"])
		if _, duplicate := emitted[file]; duplicate {
			return nil, buildErrorf("两个 bundle 生成了同一个文件 %s", file)
		}
		emitted[file] = struct{}{}
		document := bundleDocument(bundle)
		if err := putDocument(sink, file, document); err != nil {
			return nil, err
		}
	}
	if err := putDocument(sink, "images.json", imageIndex); err != nil {
		return nil, err
	}

	return &Output{
		Portal:   portal,
		Warnings: warnings,
		Notes:    notes,
	}, nil
}

func applySettingsDefaults(settings Settings) Settings {
	defaults := DefaultSettings()
	if settings.Out == "" {
		settings.Out = defaults.Out
	}
	if settings.AssetsRepo == "" {
		settings.AssetsRepo = defaults.AssetsRepo
	}
	if settings.ClientRepo == "" {
		settings.ClientRepo = defaults.ClientRepo
	}
	if settings.Ref == "" {
		settings.Ref = defaults.Ref
	}
	return settings
}

func optionalManifest(root string, warnings *[]string, label string) (Object, error) {
	if root == "" {
		return Object{}, nil
	}
	full := filepath.Join(root, filepath.FromSlash(assetsResourceManifest))
	raw, err := readJSONObject(full)
	if errors.Is(err, os.ErrNotExist) {
		*warnings = append(*warnings, fmt.Sprintf("%s: 找不到 %s，版本轴标识与 pin 将为空", label, assetsResourceManifest))
		return Object{}, nil
	}
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func readJSONObject(file string) (Object, error) {
	value, err := ReadJSON(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return nil, buildErrorf("%s: 无法解析 JSON (%s)", file, err)
	}
	object, ok := value.(map[string]any)
	if !ok || object == nil {
		return nil, buildErrorf("%s: 顶层必须是 JSON object", file)
	}
	return object, nil
}

func objectOrNil(value any) Object {
	if object, ok := value.(map[string]any); ok && object != nil {
		return object
	}
	return nil
}

func manifestBundleCategories(manifest Object) map[string]string {
	out := make(map[string]string)
	for _, rawCategory := range Arr(manifest["categories"]) {
		category := Obj(rawCategory)
		id := Str(category["id"])
		for bundle := range Obj(category["bundles"]) {
			if _, exists := out[bundle]; !exists {
				out[bundle] = id
			}
		}
	}
	return out
}

func readImagePayload(settings Settings, warnings *[]string) (any, error) {
	if settings.ImageTasks != "" {
		value, err := ReadJSON(settings.ImageTasks)
		if err != nil {
			return nil, buildErrorf("%s: 无法解析 JSON (%s)", settings.ImageTasks, err)
		}
		return value, nil
	}
	if settings.AssetsRoot == "" {
		return nil, nil
	}
	full := filepath.Join(settings.AssetsRoot, filepath.FromSlash(imageManifest))
	value, err := ReadJSON(full)
	if errors.Is(err, os.ErrNotExist) {
		*warnings = append(*warnings, fmt.Sprintf("assets: 找不到 %s，图片索引为空", imageManifest))
		return nil, nil
	}
	if err != nil {
		return nil, buildErrorf("%s: 无法解析 JSON (%s)", full, err)
	}
	return value, nil
}

func readClientRows(root string, warnings *[]string) ([]Object, error) {
	full := filepath.Join(root, filepath.FromSlash(clientItemsManifest))
	items, err := readJSONObject(full)
	if errors.Is(err, os.ErrNotExist) {
		*warnings = append(*warnings, fmt.Sprintf("client: 找不到 %s，底栏清单为空", clientItemsManifest))
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	slots := Arr(items["slots"])
	rows := make([]Object, 0, len(slots))
	for index, rawSlot := range slots {
		slot := Obj(rawSlot)
		ja, ok := slot["ja"].(string)
		if !ok || ja == "" {
			*warnings = append(*warnings, fmt.Sprintf("client/%s: 槽位 %d 缺少 ja，已跳过", clientItemsManifest, index))
			continue
		}
		var translation any
		if zh, ok := slot["zh"].(string); ok && zh != "" {
			translation = zh
		}
		manifestIndex := index
		if value, ok := exactInteger(slot["index"]); ok {
			manifestIndex = value
		}
		status := "untranslated"
		if translation != nil {
			status = "accepted"
		}
		rows = append(rows, Object{
			"slot_index":     manifestIndex,
			"item_key":       strconv.Itoa(manifestIndex),
			"source":         ja,
			"translation":    translation,
			"status":         status,
			"source_sha256":  sha256Text(ja),
			"category":       "system_ui",
			"idol":           nil,
			"repo_path":      clientItemsManifest,
			"line":           index + 1,
			"manifest_index": manifestIndex,
		})
	}
	if len(slots) == 0 {
		*warnings = append(*warnings, fmt.Sprintf("client: %s 没有 slots", clientItemsManifest))
	}
	return rows, nil
}

func readRepoRows(
	root, repoLabel, releaseVersion string,
	resolveCategory func(string, string, string) (string, bool),
	meta *Metadata,
	warnings, notes *[]string,
) (*orderedRowGroups, dedupeStats, error) {
	files, err := findJSONL(root)
	if err != nil {
		return nil, dedupeStats{}, err
	}
	groups := newOrderedRowGroups()
	newerVersions := make(map[string]int)
	noSource := newWarningCounter(warnings, func(n int) string {
		return fmt.Sprintf("%s: %d 行缺少 ja/source，已跳过", repoLabel, n)
	})
	noIdentity := newWarningCounter(warnings, func(n int) string {
		return fmt.Sprintf("%s: %d 行没有 item_key/index/slot_index，无法定位，已跳过", repoLabel, n)
	})
	noBundle := newWarningCounter(warnings, func(n int) string {
		return fmt.Sprintf("%s: %d 行缺少 bundle 且文件名推不出来，已跳过", repoLabel, n)
	})
	noVersion := newWarningCounter(warnings, func(n int) string {
		return fmt.Sprintf("%s: %d 行带 item_key 却没有 asset_version（上游布局变了吗）", repoLabel, n)
	})
	noCategory := newWarningCounter(warnings, func(n int) string {
		return fmt.Sprintf("%s: %d 行无法判定分类，已跳过", repoLabel, n)
	})
	delimiter := newWarningCounter(warnings, func(n int) string {
		return fmt.Sprintf("%s: %d 行译文含保留分隔符 | 或 ^", repoLabel, n)
	})
	mixedIdentity := newWarningCounter(warnings, func(n int) string {
		return fmt.Sprintf("%s: %d 个 bundle 内混用了不同的身份字段，按第一行决定", repoLabel, n)
	})

	for _, file := range files {
		relativePath, err := filepath.Rel(root, file)
		if err != nil {
			return nil, dedupeStats{}, err
		}
		relativePath = filepath.ToSlash(relativePath)
		fallbackBundle := stripSuffixFold(path.Base(relativePath), ".jsonl")
		err = scanJSONLines(file, func(raw []byte, lineNumber int) error {
			value, err := Decode(raw)
			if err != nil {
				return buildErrorf("%s/%s:%d: JSON 解析失败 (%s)", repoLabel, relativePath, lineNumber, err)
			}
			row := Obj(value)
			where := fmt.Sprintf("%s/%s:%d", repoLabel, relativePath, lineNumber)

			ja, ok := row["ja"].(string)
			if !ok {
				ja, ok = row["source"].(string)
			}
			if !ok {
				noSource.add()
				return nil
			}
			var translation any
			if zh, ok := row["zh"].(string); ok {
				if zh != "" {
					translation = zh
				}
			} else if translated, ok := row["translation"].(string); ok && translated != "" {
				translation = translated
			}
			identityField, identityValue, ok := rowIdentity(row)
			if !ok {
				noIdentity.add()
				return nil
			}
			bundle := fallbackBundle
			if rawBundle, exists := row["bundle"]; exists && rawBundle != nil {
				bundle = strings.TrimSpace(Str(rawBundle))
			}
			if bundle == "" {
				noBundle.add()
				return nil
			}

			version, err := assetVersionOf(row)
			if err != nil {
				return err
			}
			if version != "" {
				if releaseVersion != "" && versionGreater(version, releaseVersion) {
					newerVersions[version]++
					return nil
				}
			} else if identityField == "item_key" {
				if _, hasClientVersion := row["client_version"]; !hasClientVersion {
					noVersion.add()
				}
			}

			declaredSHA := strings.ToLower(strings.TrimSpace(Str(row["source_sha256"])))
			computedSHA := sha256Text(ja)
			if declaredSHA != "" && declaredSHA != computedSHA {
				return buildErrorf("%s: source_sha256 与 ja 不一致（声明 %s，实算 %s）", where, declaredSHA, computedSHA)
			}
			if text, ok := translation.(string); ok && (strings.Contains(text, "|") || strings.Contains(text, "^")) {
				delimiter.add()
			}

			category, resolved := resolveCategory(bundle, identityValue, relativePath)
			if !resolved {
				noCategory.add()
				return nil
			}
			slotIndex := any(nil)
			if rawSlot, exists := row["slot_index"]; exists && rawSlot != nil && Str(rawSlot) != "" {
				if value, finite := numericValue(rawSlot); finite {
					slotIndex = value
				}
			}
			if slotIndex == nil && identityField == "index" {
				if value, finite := numericValue(identityValue); finite {
					slotIndex = value
				}
			}
			var versionValue any
			if version != "" {
				versionValue, _ = numericValue(version)
			}
			var idol any
			if detected := meta.DetectIdol(bundle, identityValue, ja); detected != nil {
				idol = detected
				// Rows only read this per-build immutable catalog object. Preserve
				// DetectIdol's detached return contract for all other callers.
				if canonical := meta.IdolMap[Str(detected["code"])]; canonical != nil {
					idol = canonical
				}
			}
			entry := Object{
				"slot_index":     slotIndex,
				"item_key":       identityValue,
				"identity_field": identityField,
				"version":        versionValue,
				"source":         ja,
				"translation":    translation,
				"status":         displayStatus(row, translation),
				"source_sha256":  computedSHA,
				"category":       category,
				"idol":           idol,
				"repo_path":      relativePath,
				"line":           lineNumber,
			}
			if existing := groups.rows[bundle]; len(existing) > 0 &&
				Str(existing[0].get("identity_field")) != identityField {
				mixedIdentity.add()
			}
			groups.add(bundle, entry)
			return nil
		})
		if err != nil {
			return nil, dedupeStats{}, err
		}
	}

	versionKeys := make([]string, 0, len(newerVersions))
	for version := range newerVersions {
		versionKeys = append(versionKeys, version)
	}
	sort.Strings(versionKeys)
	for _, version := range versionKeys {
		*warnings = append(*warnings, fmt.Sprintf(
			"%s: 跳过 %d 行（asset_version=%s 比发布版本 %s 更新，不属于本次发布）",
			repoLabel,
			newerVersions[version],
			version,
			releaseVersion,
		))
	}
	for _, counter := range []*warningCounter{
		noSource, noIdentity, noBundle, noVersion, noCategory, delimiter, mixedIdentity,
	} {
		counter.flush()
	}
	dedupe := dedupeRows(groups, repoLabel, notes)
	return groups, dedupe, nil
}

func findJSONL(root string) ([]string, error) {
	candidates := []string{
		filepath.Join(root, "locales"),
		filepath.Join(root, "lyrics"),
	}
	scoped := make([]string, 0, 2)
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			scoped = append(scoped, candidate)
		}
	}
	roots := scoped
	if len(roots) == 0 {
		roots = []string{root}
	}
	files := make([]string, 0)
	for _, walkRoot := range roots {
		if info, err := os.Stat(walkRoot); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		} else if !info.IsDir() {
			continue
		}
		err := filepath.WalkDir(walkRoot, func(full string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == ".git" && full != walkRoot {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.Type().IsRegular() && strings.HasSuffix(strings.ToLower(entry.Name()), ".jsonl") {
				files = append(files, full)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func scanJSONLines(file string, visit func([]byte, int) error) error {
	handle, err := os.Open(file)
	if err != nil {
		return err
	}
	defer handle.Close()
	reader := bufio.NewReader(handle)
	lineNumber := 0
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			lineNumber++
			line = bytesTrimLineEnding(line)
			if len(strings.TrimSpace(string(line))) > 0 {
				if visitErr := visit(line, lineNumber); visitErr != nil {
					return visitErr
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func bytesTrimLineEnding(raw []byte) []byte {
	if len(raw) > 0 && raw[len(raw)-1] == '\n' {
		raw = raw[:len(raw)-1]
	}
	if len(raw) > 0 && raw[len(raw)-1] == '\r' {
		raw = raw[:len(raw)-1]
	}
	return raw
}

func rowIdentity(row Object) (string, string, bool) {
	for _, field := range []string{"item_key", "index", "slot_index"} {
		value, exists := row[field]
		if !exists || value == nil || Str(value) == "" {
			continue
		}
		switch value.(type) {
		case map[string]any, []any:
			continue
		}
		return field, strings.TrimSpace(Str(value)), true
	}
	return "", "", false
}

func versionGreater(left, right string) bool {
	a, okA := new(big.Int).SetString(left, 10)
	b, okB := new(big.Int).SetString(right, 10)
	if !okA || !okB {
		return false
	}
	return a.Cmp(b) > 0
}

func dedupeRows(groups *orderedRowGroups, repoLabel string, notes *[]string) dedupeStats {
	stats := dedupeStats{droppedByCategory: make(map[string]int)}
	droppedByBundle := make(map[string]int)
	droppedBundleOrder := make([]string, 0)
	for _, bundle := range groups.order {
		rows := groups.rows[bundle]
		byIdentity := make(map[string]sourceRow)
		identityOrder := make([]string, 0, len(rows))
		for _, row := range rows {
			key := Str(row.get("identity_field")) + "\x00" + Str(row.get("item_key"))
			existing, exists := byIdentity[key]
			if !exists {
				byIdentity[key] = row
				identityOrder = append(identityOrder, key)
				continue
			}
			if betterRow(row, existing, bundle) {
				if row.get("source") != existing.get("source") ||
					row.get("translation") != existing.get("translation") ||
					row.get("status") != existing.get("status") {
					stats.upgraded++
				}
				byIdentity[key] = row
			} else if row.get("source") != existing.get("source") ||
				row.get("translation") != existing.get("translation") ||
				row.get("status") != existing.get("status") {
				stats.upgraded++
			}
			stats.dropped++
			kept := byIdentity[key]
			stats.droppedByCategory[Str(kept.get("category"))]++
			if _, exists := droppedByBundle[bundle]; !exists {
				droppedBundleOrder = append(droppedBundleOrder, bundle)
			}
			droppedByBundle[bundle]++
		}
		deduped := make([]sourceRow, 0, len(identityOrder))
		for _, key := range identityOrder {
			deduped = append(deduped, byIdentity[key])
		}
		groups.rows[bundle] = deduped
	}
	if stats.dropped > 0 {
		sort.SliceStable(droppedBundleOrder, func(i, j int) bool {
			return droppedByBundle[droppedBundleOrder[i]] > droppedByBundle[droppedBundleOrder[j]]
		})
		if len(droppedBundleOrder) > 3 {
			droppedBundleOrder = droppedBundleOrder[:3]
		}
		concentrated := make([]string, 0, len(droppedBundleOrder))
		for _, bundle := range droppedBundleOrder {
			concentrated = append(concentrated, fmt.Sprintf("%s(%d)", bundle, droppedByBundle[bundle]))
		}
		*notes = append(*notes, fmt.Sprintf(
			"%s: 同一 item_key 出现在多个文件里的重复副本 %d 行已去重（保留版本更新/权威文件的那一份；%d 行内容因此被更新的版本覆盖；集中在 %s）",
			repoLabel,
			stats.dropped,
			stats.upgraded,
			strings.Join(concentrated, "、"),
		))
	}
	return stats
}

func betterRow(candidate, existing sourceRow, bundle string) bool {
	candidateVersion := rowVersion(candidate)
	existingVersion := rowVersion(existing)
	if candidateVersion != existingVersion {
		return candidateVersion > existingVersion
	}
	candidateCanonical := canonicalRepoRank(candidate, bundle)
	existingCanonical := canonicalRepoRank(existing, bundle)
	if candidateCanonical != existingCanonical {
		return candidateCanonical > existingCanonical
	}
	return Str(candidate.get("repo_path")) < Str(existing.get("repo_path"))
}

func rowVersion(row sourceRow) int64 {
	if row.get("version") == nil {
		return -1
	}
	value := int64(Num(row.get("version")))
	if value < -1 {
		return -1
	}
	return value
}

func canonicalRepoRank(row sourceRow, bundle string) int {
	base := stripSuffixFold(path.Base(filepath.ToSlash(Str(row.get("repo_path")))), ".jsonl")
	canonicalBase := stripSuffixFold(bundle, ".json")
	if base == canonicalBase {
		return 1
	}
	return 0
}

func groupIntoFiles(groups *orderedRowGroups, options groupOptions) []Bundle {
	bundleNames := append([]string(nil), groups.order...)
	sort.Strings(bundleNames)
	out := make([]Bundle, 0)
	for _, bundle := range bundleNames {
		rows := groups.rows[bundle]
		byCategory := make(map[string][]sourceRow)
		categoryEncounter := make([]string, 0)
		for _, row := range rows {
			category := Str(row.get("category"))
			if _, exists := byCategory[category]; !exists {
				categoryEncounter = append(categoryEncounter, category)
			}
			byCategory[category] = append(byCategory[category], row)
		}
		categories := categoryEncounter
		sort.SliceStable(categories, func(i, j int) bool {
			return categoryIndex(options.categoryOrder, categories[i]) < categoryIndex(options.categoryOrder, categories[j])
		})
		for _, category := range categories {
			scoped := byCategory[category]
			slotBased := orderRows(scoped)
			pages := splitRows(scoped, options.maxRows)
			offset := 0
			for index, pageRows := range pages {
				page := any(nil)
				if len(pages) > 1 {
					page = index + 1
				}
				bundleFile := buildBundleFile(bundle, category, pageRows, options, page, offset, len(pages), slotBased)
				out = append(out, bundleFile)
				offset += len(pageRows)
			}
		}
	}
	return out
}

func categoryIndex(order []string, value string) int {
	for index, item := range order {
		if item == value {
			return index
		}
	}
	return -1
}

func orderRows(rows []sourceRow) bool {
	explicit := len(rows) > 0
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.get("slot_index") == nil {
			explicit = false
			break
		}
		key := Str(row.get("slot_index"))
		if _, duplicate := seen[key]; duplicate {
			explicit = false
			break
		}
		seen[key] = struct{}{}
	}
	if explicit {
		sort.SliceStable(rows, func(i, j int) bool {
			left := Num(rows[i].get("slot_index"))
			right := Num(rows[j].get("slot_index"))
			if left != right {
				return left < right
			}
			return Str(rows[i].get("item_key")) < Str(rows[j].get("item_key"))
		})
		return true
	}
	sort.SliceStable(rows, func(i, j int) bool {
		leftPath := Str(rows[i].get("repo_path"))
		rightPath := Str(rows[j].get("repo_path"))
		if leftPath != rightPath {
			return leftPath < rightPath
		}
		return Int(rows[i].get("line")) < Int(rows[j].get("line"))
	})
	return false
}

func splitRows(rows []sourceRow, maxRows int) [][]sourceRow {
	if maxRows < 1 {
		maxRows = defaultMaxRowsPerPage
	}
	if len(rows) <= maxRows {
		return [][]sourceRow{rows}
	}
	pages := make([][]sourceRow, 0, (len(rows)+maxRows-1)/maxRows)
	for start := 0; start < len(rows); start += maxRows {
		end := start + maxRows
		if end > len(rows) {
			end = len(rows)
		}
		pages = append(pages, rows[start:end])
	}
	return pages
}

func buildBundleFile(
	bundle, category string,
	rows []sourceRow,
	options groupOptions,
	page any,
	offset, pageCount int,
	slotBased bool,
) Bundle {
	canonicalPath := canonicalPathForRows(rows, bundle)
	fileBase := bundleFileBase(bundle)
	file := fmt.Sprintf("bundles/%s/%s.json", category, fileBase)
	if page != nil {
		file = fmt.Sprintf("bundles/%s/%s.p%d.json", category, fileBase, Int(page))
	}
	var assetVersion any
	if options.assetVersion != "" {
		assetVersion = options.assetVersion
	}
	var clientVersion any
	if options.clientVersion != "" {
		clientVersion = options.clientVersion
	}
	var repoPath any
	if canonicalPath != "" {
		repoPath = canonicalPath
	}
	categoryRule := Obj(Obj(options.categoryRules)[category])
	record := Object{
		"bundle":         bundle,
		"base":           stripSuffixFold(bundle, ".unity3d"),
		"file":           file,
		"file_base":      fileBase,
		"page":           page,
		"page_count":     pageCount,
		"first_index":    offset + 1,
		"last_index":     offset + len(rows),
		"category":       category,
		"domain":         Str(categoryRule["domain"]),
		"channel":        options.channel,
		"slot_based":     slotBased,
		"asset_version":  assetVersion,
		"client_version": clientVersion,
		"repo_path":      repoPath,
		"total":          len(rows),
	}
	counts := statusCounts(rows)
	record["translated"] = counts["accepted"]
	record["pending"] = counts["pending"]
	record["untranslated"] = counts["untranslated"]
	record["not_needed"] = counts["not_needed"]
	idol := dominantIdol(rows)
	if idol == nil {
		record["idol"] = nil
	} else {
		record["idol"] = idol
	}
	if options.channel == "assets" && options.resolveSong != nil {
		if song := options.resolveSong(bundle); song != nil {
			record["song"] = projectSong(song, Str(record["base"]))
		}
	}
	identityField := "item_key"
	if len(rows) > 0 && Str(rows[0].get("identity_field")) != "" {
		identityField = Str(rows[0].get("identity_field"))
	}
	editKind := "jsonl"
	if options.channel == "client" {
		editKind = "manifest"
	}
	record["edit"] = Object{
		"kind":           editKind,
		"repo":           options.repo,
		"ref":            options.ref,
		"path":           repoPath,
		"identity_field": identityField,
	}
	return Bundle{Record: record, sourceRows: rows, SlotBased: slotBased}
}

func canonicalPathForRows(rows []sourceRow, bundle string) string {
	canonicalBase := stripSuffixFold(bundle, ".json")
	for _, row := range rows {
		repoPath := Str(row.get("repo_path"))
		base := stripSuffixFold(path.Base(repoPath), ".jsonl")
		if base == canonicalBase {
			return repoPath
		}
	}
	tally := make(map[string]int)
	order := make([]string, 0)
	for _, row := range rows {
		repoPath := Str(row.get("repo_path"))
		if _, exists := tally[repoPath]; !exists {
			order = append(order, repoPath)
		}
		tally[repoPath]++
	}
	sort.SliceStable(order, func(i, j int) bool {
		if tally[order[i]] != tally[order[j]] {
			return tally[order[i]] > tally[order[j]]
		}
		return order[i] < order[j]
	})
	if len(order) == 0 {
		return ""
	}
	return order[0]
}

func statusCounts(rows []sourceRow) map[string]int {
	counts := map[string]int{
		"accepted": 0, "pending": 0, "untranslated": 0, "not_needed": 0,
	}
	for _, row := range rows {
		status := strings.ToLower(Str(row.get("status")))
		switch status {
		case "accepted":
			counts["accepted"]++
		case "pending", "needs_review":
			counts["pending"]++
		case "not_needed":
			counts["not_needed"]++
		default:
			counts["untranslated"]++
		}
	}
	return counts
}

func dominantIdol(rows []sourceRow) Object {
	type idolCount struct {
		code  string
		count int
	}
	tally := make(map[string]int)
	for _, row := range rows {
		idol := objectOrNil(row.get("idol"))
		if idol == nil || Str(idol["code"]) == "" {
			continue
		}
		tally[Str(idol["code"])]++
	}
	var best idolCount
	for code, count := range tally {
		if best.code == "" || count > best.count || (count == best.count && code < best.code) {
			best = idolCount{code: code, count: count}
		}
	}
	if best.code == "" {
		return nil
	}
	for _, row := range rows {
		idol := objectOrNil(row.get("idol"))
		if idol != nil && Str(idol["code"]) == best.code {
			return idol
		}
	}
	return nil
}

func projectSong(song Object, fallbackBase string) Object {
	nameJA := Str(song["name_ja"])
	if nameJA == "" {
		nameJA = fallbackBase
	}
	titleSource := objectOrNil(song["title_source"])
	var songType any
	if value := Str(song["type"]); value != "" {
		songType = value
	} else if titleSource != nil {
		songType = nil
	} else {
		songType = "All"
	}
	var variantOf any
	if value := Str(song["variant_of"]); value != "" {
		variantOf = value
	}
	out := Object{
		"name_ja":     nameJA,
		"name_zh":     Str(song["name_zh"]),
		"type":        songType,
		"mst_song_id": Int(song["mst_song_id"]),
		"variant_of":  variantOf,
	}
	for _, field := range []string{"canonical_key", "default_singer_ids", "default_singers"} {
		if value, exists := song[field]; exists {
			out[field] = Clone(value)
		}
	}
	if titleSource != nil {
		out["title_source"] = Clone(titleSource)
	}
	return out
}

func nullableRelease(release Object, fields []string) any {
	if release == nil {
		return nil
	}
	out := make(Object, len(fields))
	for _, field := range fields {
		out[field] = Str(release[field])
	}
	return out
}

func portalDomains(meta *Metadata, counts map[string]*domainAggregate) []Object {
	out := make([]Object, 0, len(meta.DomainOrder))
	for _, id := range meta.DomainOrder {
		rule := Obj(meta.DomainMeta)[id]
		count := counts[id]
		if count == nil {
			count = &domainAggregate{}
		}
		out = append(out, Object{
			"id":         id,
			"name":       Str(Obj(rule)["name"]),
			"icon":       Str(Obj(rule)["icon"]),
			"total":      count.total,
			"translated": count.translated,
			"not_needed": count.notNeeded,
		})
	}
	return out
}

func portalCategories(meta *Metadata, counts map[string]*categoryAggregate) []Object {
	out := make([]Object, 0, len(meta.CategoryOrder))
	for _, id := range meta.CategoryOrder {
		rule := Obj(Obj(meta.CategoryRules)[id])
		count := counts[id]
		if count == nil {
			count = &categoryAggregate{}
		}
		out = append(out, Object{
			"id":         id,
			"domain":     Str(rule["domain"]),
			"name":       Str(rule["name"]),
			"icon":       Str(rule["icon"]),
			"unit":       Str(rule["unit"]),
			"entry":      Str(rule["entry"]),
			"bundles":    count.bundles,
			"files":      count.files,
			"total":      count.total,
			"translated": count.translated,
			"not_needed": count.notNeeded,
		})
	}
	return out
}

func portalImageCategories(meta *Metadata, images Object) []Object {
	imageCounts := Obj(images["categories"])
	out := make([]Object, 0, len(meta.ImageCategoryOrder))
	for _, id := range meta.ImageCategoryOrder {
		rule := Obj(Obj(meta.ImageCategoryRules)[id])
		out = append(out, Object{
			"id":    id,
			"name":  Str(Obj(rule)["icon"]) + " " + Str(Obj(rule)["name"]),
			"count": Int(imageCounts[id]),
		})
	}
	return out
}

func reconcileAssets(
	manifest Object,
	dedupe dedupeStats,
	assetsCategoryRows map[string]int,
	categoryCounts map[string]*categoryAggregate,
	warnings *[]string,
) {
	if manifest == nil {
		return
	}
	for _, rawCategory := range Arr(manifest["categories"]) {
		category := Obj(rawCategory)
		id := Str(category["id"])
		if _, known := categoryCounts[id]; !known {
			if Int(category["total"]) > 0 {
				*warnings = append(*warnings, fmt.Sprintf(
					"对账：清单里有分类 %s，本生成器不认识，其 %d 行没有产出",
					id,
					Int(category["total"]),
				))
			}
			continue
		}
		computed := assetsCategoryRows[id]
		categoryTotal, totalIsNumber := numericValue(category["total"])
		expected := int(categoryTotal) - dedupe.droppedByCategory[id]
		if _, present := category["total"]; present && totalIsNumber && computed != expected {
			*warnings = append(*warnings, fmt.Sprintf(
				"对账：分类 %s 行数不一致 —— 生成 %d，清单 %d（去重 %d 行后应为 %d）",
				id,
				computed,
				int(categoryTotal),
				dedupe.droppedByCategory[id],
				expected,
			))
		}
	}
	totals := Obj(manifest["totals"])
	if rawTotal, present := totals["total"]; present {
		totalNumber, totalIsNumber := numericValue(rawTotal)
		if !totalIsNumber {
			return
		}
		manifestTotal := int(totalNumber)
		accounted := 0
		for _, rawCategory := range Arr(manifest["categories"]) {
			category := Obj(rawCategory)
			id := Str(category["id"])
			accounted += assetsCategoryRows[id] + dedupe.droppedByCategory[id]
		}
		if accounted != manifestTotal {
			*warnings = append(*warnings, fmt.Sprintf(
				"对账：assets 轴总行数不一致 —— 清单列出的分类合计 %d（含去重 %d 行），清单 totals 是 %d",
				accounted,
				dedupe.dropped,
				manifestTotal,
			))
		}
	}
}

func reconcileImages(payload any, images Object, warnings *[]string) {
	payloadObject := objectOrNil(payload)
	if payloadObject == nil {
		return
	}
	counts := Obj(payloadObject["counts"])
	total, ok := numericValue(counts["total_images"])
	if !ok {
		return
	}
	if Int(images["manifest_total"]) != int(total) {
		*warnings = append(*warnings, fmt.Sprintf(
			"对账：图片数不一致 —— 生成 %d，清单 %d",
			Int(images["manifest_total"]),
			int(total),
		))
	}
}

func generatedAt(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if epoch := os.Getenv("SOURCE_DATE_EPOCH"); epoch != "" {
		seconds, err := strconv.ParseFloat(epoch, 64)
		if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
			return "", buildErrorf("SOURCE_DATE_EPOCH 不是有效时间戳：%q", epoch)
		}
		return time.Unix(0, int64(seconds*float64(time.Second))).UTC().Format(defaultGeneratedAtLayout), nil
	}
	return time.Now().UTC().Format(defaultGeneratedAtLayout), nil
}

func uniqueLyricRecords(bundles []Bundle) []Object {
	seen := make(map[string]struct{})
	out := make([]Object, 0)
	for _, bundle := range bundles {
		record := bundle.Record
		if Str(record["category"]) != "lyrics" || Str(record["channel"]) != "assets" {
			continue
		}
		name := Str(record["bundle"])
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, record)
	}
	return out
}

func buildCatalogueEntries(bundles []Bundle) []Object {
	type aggregate struct {
		entry Object
		pages []any
	}
	entries := make(map[string]*aggregate)
	order := make([]string, 0)
	for _, bundle := range bundles {
		record := bundle.Record
		key := Str(record["category"]) + "\x00" + Str(record["bundle"])
		current, exists := entries[key]
		if !exists {
			copied := Obj(Clone(record))
			for _, field := range []string{
				"file_base", "page", "page_count", "first_index", "last_index",
				"total", "translated", "pending", "untranslated", "not_needed",
			} {
				delete(copied, field)
			}
			copied["total"] = 0
			copied["translated"] = 0
			copied["pending"] = 0
			copied["untranslated"] = 0
			copied["not_needed"] = 0
			copied["page_count"] = Int(record["page_count"])
			pages := make([]any, 0)
			copied["pages"] = pages
			current = &aggregate{entry: copied, pages: pages}
			entries[key] = current
			order = append(order, key)
		}
		current.entry["total"] = Int(current.entry["total"]) + Int(record["total"])
		current.entry["translated"] = Int(current.entry["translated"]) + Int(record["translated"])
		current.entry["pending"] = Int(current.entry["pending"]) + Int(record["pending"])
		current.entry["untranslated"] = Int(current.entry["untranslated"]) + Int(record["untranslated"])
		current.entry["not_needed"] = Int(current.entry["not_needed"]) + Int(record["not_needed"])
		current.pages = append(current.pages, Object{
			"file":         record["file"],
			"page":         record["page"],
			"first_index":  record["first_index"],
			"last_index":   record["last_index"],
			"total":        record["total"],
			"translated":   record["translated"],
			"pending":      record["pending"],
			"untranslated": record["untranslated"],
			"not_needed":   record["not_needed"],
		})
		current.entry["pages"] = current.pages
	}
	out := make([]Object, 0, len(order))
	for _, key := range order {
		out = append(out, entries[key].entry)
	}
	return out
}

func bundleDocument(bundle Bundle) Object {
	record := bundle.Record
	rows := bundle.compactRows()
	lines := make([]Object, 0, len(rows))
	firstIndex := Int(record["first_index"])
	edit := Obj(record["edit"])
	canonicalPath := Str(edit["path"])
	for index, row := range rows {
		var idolCode any
		if idol := objectOrNil(row.get("idol")); idol != nil {
			idolCode = Str(idol["code"])
		}
		line := Object{
			"index":         firstIndex + index,
			"slot_index":    row.get("slot_index"),
			"item_key":      row.get("item_key"),
			"source":        row.get("source"),
			"translation":   row.get("translation"),
			"status":        row.get("status"),
			"idol_code":     idolCode,
			"source_sha256": row.get("source_sha256"),
			"line":          row.get("line"),
		}
		if Str(row.get("category")) != Str(record["category"]) {
			line["category"] = row.get("category")
		}
		if Str(row.get("repo_path")) != canonicalPath {
			line["edit_path"] = row.get("repo_path")
		}
		if row.hasManifestIndex() {
			line["manifest_index"] = row.get("manifest_index")
		}
		lines = append(lines, line)
	}
	participants := Clone(record["participants"])
	if participants == nil {
		participants = []any{}
	}
	return Object{
		"bundle":           record["bundle"],
		"base":             record["base"],
		"channel":          record["channel"],
		"category":         record["category"],
		"domain":           record["domain"],
		"slot_based":       bundle.SlotBased,
		"asset_version":    record["asset_version"],
		"client_version":   record["client_version"],
		"repo_path":        record["repo_path"],
		"edit":             edit,
		"song":             nullableValue(record["song"]),
		"idol":             nullableValue(record["idol"]),
		"title":            nullableValue(record["title"]),
		"reading_category": Str(record["reading_category"]),
		"topic":            nullableValue(record["topic"]),
		"participants":     participants,
		"page":             record["page"],
		"page_count":       record["page_count"],
		"first_index":      record["first_index"],
		"last_index":       record["last_index"],
		"total_lines":      len(rows),
		"translated":       record["translated"],
		"pending":          record["pending"],
		"untranslated":     record["untranslated"],
		"not_needed":       record["not_needed"],
		"lines":            lines,
	}
}

func nullableValue(value any) any {
	if value == nil {
		return nil
	}
	if object, ok := value.(map[string]any); ok && len(object) == 0 {
		return nil
	}
	return value
}

func sha256Text(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func numericValue(value any) (float64, bool) {
	if value == nil {
		return 0, true
	}
	if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
		return 0, true
	}
	number := Num(value)
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}
	return number, true
}

func exactInteger(value any) (int, bool) {
	var number float64
	switch typed := value.(type) {
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil {
			return 0, false
		}
		number = parsed
	case float64:
		number = typed
	case int:
		number = float64(typed)
	case int64:
		number = float64(typed)
	default:
		return 0, false
	}
	if math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number {
		return 0, false
	}
	return int(number), true
}

func gitHeadOf(directory string) string {
	if directory == "" {
		return ""
	}
	command := exec.Command("git", "-C", directory, "rev-parse", "HEAD")
	raw, err := command.Output()
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(string(raw)))
}
