package builddata

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const fixtureGeneratedAt = "2026-01-01T00:00:00Z"

func fixtureRoot(t *testing.T, name string) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "test_helpers", "fixtures", name)
}

func fixtureSettings(t *testing.T) Settings {
	t.Helper()
	settings := DefaultSettings()
	settings.AssetsRoot = fixtureRoot(t, "assets-repo")
	settings.ClientRoot = fixtureRoot(t, "client-repo")
	settings.GeneratedAt = fixtureGeneratedAt
	settings.PortalCommit = "0123456789abcdef0123456789abcdef01234567"
	return settings
}

func buildFixture(t *testing.T, overrides Settings) *Output {
	t.Helper()
	settings := fixtureSettings(t)
	settings.Out = t.TempDir()
	if overrides.AssetsRoot != "" {
		settings.AssetsRoot = overrides.AssetsRoot
	}
	if overrides.ClientRoot != "" {
		settings.ClientRoot = overrides.ClientRoot
	}
	if overrides.ImageTasks != "" {
		settings.ImageTasks = overrides.ImageTasks
	}
	if overrides.GeneratedAt != "" {
		settings.GeneratedAt = overrides.GeneratedAt
	}
	if overrides.MaxRowsPerPage != "" {
		settings.MaxRowsPerPage = overrides.MaxRowsPerPage
	}
	if overrides.ImageBase != "" {
		settings.ImageBase = overrides.ImageBase
	}
	output, err := Build(settings)
	if err != nil {
		t.Fatalf("Build(%+v) returned %v", settings, err)
	}
	return output
}

func decodeFile(t *testing.T, output *Output, file string) Object {
	t.Helper()
	raw, ok := output.Files[file]
	if !ok {
		t.Fatalf("expected generated file %s", file)
	}
	value, err := Decode(raw)
	if err != nil {
		t.Fatalf("decode %s: %v", file, err)
	}
	return Obj(value)
}

func TestGeneratorFixtureContract(t *testing.T) {
	output := buildFixture(t, Settings{})
	if directory := os.Getenv("W2_GENERATOR_OUTPUT_DIR"); directory != "" {
		writeGeneratedTree(t, directory, output.Files)
	}
	portal := output.Portal

	expectedTotals := Object{
		"total":            31,
		"translated":       27,
		"pending":          1,
		"untranslated":     2,
		"not_needed":       1,
		"bundles":          8,
		"files":            8,
		"progress_percent": 90,
	}
	actualTotals := Obj(Clone(portal["totals"]))
	for _, field := range []string{"total", "translated", "pending", "untranslated", "not_needed", "bundles", "files"} {
		actualTotals[field] = Int(actualTotals[field])
	}
	actualTotals["progress_percent"] = int(Num(actualTotals["progress_percent"]))
	if !reflect.DeepEqual(actualTotals, expectedTotals) {
		t.Fatalf("portal totals = %#v, want %#v", actualTotals, expectedTotals)
	}
	if len(output.Files) != 89 {
		t.Fatalf("generated %d files, want 89", len(output.Files))
	}

	expectedWarnings := []string{
		"assets: 跳过 1 行（asset_version=9999999 比发布版本 1077710 更新，不属于本次发布）",
		"对账：分类 system_ui 行数不一致 —— 生成 3，清单 5（去重 1 行后应为 4）",
		"对账：assets 轴总行数不一致 —— 清单列出的分类合计 16（含去重 15 行），清单 totals 是 17",
	}
	if !reflect.DeepEqual(output.Warnings, expectedWarnings) {
		t.Fatalf("warnings = %#v, want %#v", output.Warnings, expectedWarnings)
	}
	expectedNotes := []string{
		"assets: 同一 item_key 出现在多个文件里的重复副本 15 行已去重（保留版本更新/权威文件的那一份；1 行内容因此被更新的版本覆盖；集中在 scrobj_smile1.unity3d(10)、scrobj_angelp.unity3d(4)、ui_common.gtx(1)）",
		"assets: 2 个 bundle 不在清单 categories[].bundles 里（歌词 + 少量历史 bundle），分类按名字规则判定",
		"images: 1 个任务没有中文版文件，列为未汉化",
		"images: 未提供图片覆盖清单，无法列出尚未收录的资源包",
	}
	if !reflect.DeepEqual(output.Notes, expectedNotes) {
		t.Fatalf("notes = %#v, want %#v", output.Notes, expectedNotes)
	}

	sources := Obj(portal["sources"])
	assetsSource := Obj(sources["assets"])
	clientSource := Obj(sources["client"])
	if assetsSource["commit"] != "a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2" {
		t.Fatalf("assets source commit = %#v", assetsSource["commit"])
	}
	if clientSource["commit"] != "cccccccccccccccccccccccccccccccccccccccc" {
		t.Fatalf("client source commit = %#v", clientSource["commit"])
	}
	releases := Obj(portal["releases"])
	if Str(Obj(releases["assets"])["asset_version"]) != "1077710" ||
		Str(Obj(releases["client"])["client_version"]) != "9.0.200" {
		t.Fatalf("releases = %#v", releases)
	}
}

func TestGeneratorDeduplicationAndEditPaths(t *testing.T) {
	output := buildFixture(t, Settings{})
	ui := decodeFile(t, output, "bundles/system_ui/ui_common.gtx.json")
	if Int(ui["total_lines"]) != 3 {
		t.Fatalf("ui_common total_lines = %#v, want 3", ui["total_lines"])
	}
	lines := Arr(ui["lines"])
	var delta Object
	for _, raw := range lines {
		if Str(Obj(raw)["item_key"]) == "ui_common_0003" {
			delta = Obj(raw)
		}
	}
	if delta == nil {
		t.Fatal("ui_common_0003 was not retained")
	}
	if Str(delta["translation"]) != "就如同挥手道别一般（新版本）" || Str(delta["status"]) != "accepted" {
		t.Fatalf("updated row = %#v", delta)
	}
	if Str(delta["edit_path"]) != "locales/master/official-1077710-untranslated.jsonl" {
		t.Fatalf("delta edit_path = %#v", delta["edit_path"])
	}
	if edit := Obj(ui["edit"]); Str(edit["path"]) != "locales/master/ui_common.gtx.jsonl" {
		t.Fatalf("bundle canonical edit path = %#v", edit)
	}

	lyrics := decodeFile(t, output, "bundles/lyrics/scrobj_smile1.json")
	if lyrics["slot_based"] != true {
		t.Fatalf("scrobj_smile1 slot_based = %#v", lyrics["slot_based"])
	}
	slotIndexes := make([]string, 0)
	itemKeys := make([]string, 0)
	for _, raw := range Arr(lyrics["lines"]) {
		line := Obj(raw)
		slotIndexes = append(slotIndexes, Str(line["slot_index"]))
		itemKeys = append(itemKeys, Str(line["item_key"]))
	}
	expectedIndexes := []string{"85", "148", "191", "248", "309", "363", "444", "516", "589", "668"}
	if !reflect.DeepEqual(slotIndexes, expectedIndexes) || !reflect.DeepEqual(itemKeys, expectedIndexes) {
		t.Fatalf("lyric ordering = %#v / %#v", slotIndexes, itemKeys)
	}
	lyricsIndex := decodeFile(t, output, "catalogue/lyrics.json")
	for _, raw := range Arr(lyricsIndex["bundles"]) {
		entry := Obj(raw)
		if entry["idol"] != nil {
			t.Fatalf("lyric catalogue idol must stay null: %#v", entry["idol"])
		}
	}

	systemIndex := decodeFile(t, output, "catalogue/system_ui.json")
	systemBundles := make([]string, 0)
	for _, raw := range Arr(systemIndex["bundles"]) {
		systemBundles = append(systemBundles, Str(Obj(raw)["bundle"]))
	}
	expectedSystemOrder := []string{"ui_common.gtx", "manifests/bottom-bar.manifest.json"}
	if !reflect.DeepEqual(systemBundles, expectedSystemOrder) {
		t.Fatalf("system_ui order = %#v, want %#v", systemBundles, expectedSystemOrder)
	}

	client := decodeFile(t, output, "bundles/system_ui/manifests_bottom-bar.manifest.json")
	if Int(client["total_lines"]) != 2 || Str(Obj(client["edit"])["kind"]) != "manifest" {
		t.Fatalf("client manifest projection = %#v", client)
	}
	clientLines := Arr(client["lines"])
	if Int(Obj(clientLines[0])["manifest_index"]) != 0 || Int(Obj(clientLines[1])["manifest_index"]) != 1 {
		t.Fatalf("client manifest identity was not preserved: %#v", clientLines)
	}

	miraiLibrary := decodeFile(t, output, "library/idols/014mir.json")
	otherBundles := make([]string, 0)
	for _, raw := range Arr(miraiLibrary["other"]) {
		otherBundles = append(otherBundles, Str(Obj(raw)["bundle"]))
	}
	expectedOtherOrder := []string{"card_episode_014mir_01.gtx", "st_014mir_01.gtx"}
	if !reflect.DeepEqual(otherBundles, expectedOtherOrder) {
		t.Fatalf("library other order = %#v, want %#v", otherBundles, expectedOtherOrder)
	}
}

func TestGeneratorPagination(t *testing.T) {
	output := buildFixture(t, Settings{MaxRowsPerPage: "2"})
	index := decodeFile(t, output, "catalogue/lyrics.json")
	var smile Object
	for _, raw := range Arr(index["bundles"]) {
		entry := Obj(raw)
		if Str(entry["bundle"]) == "scrobj_smile1.unity3d" {
			smile = entry
		}
	}
	if smile == nil {
		t.Fatal("scrobj_smile1 catalogue entry is missing")
	}
	pages := Arr(smile["pages"])
	if len(pages) != 5 {
		t.Fatalf("scrobj_smile1 pages = %#v", pages)
	}
	first := decodeFile(t, output, Str(Obj(pages[0])["file"]))
	third := decodeFile(t, output, Str(Obj(pages[2])["file"]))
	firstLine := Obj(Arr(first["lines"])[0])
	thirdLine := Obj(Arr(third["lines"])[0])
	if Str(firstLine["slot_index"]) != "85" || Str(thirdLine["slot_index"]) != "309" {
		t.Fatalf("page boundaries are wrong: %#v / %#v", first, third)
	}
}

func TestGeneratorImagesAndOutputCompleteness(t *testing.T) {
	output := buildFixture(t, Settings{})
	images := decodeFile(t, output, "images.json")
	if Int(images["total"]) != 4 {
		t.Fatalf("image total = %#v, want 4", images["total"])
	}
	tasks := Arr(images["tasks"])
	if len(tasks) != 4 {
		t.Fatalf("image tasks = %#v", tasks)
	}
	var banner, tutorial Object
	for _, raw := range tasks {
		task := Obj(raw)
		switch {
		case strings.HasPrefix(Str(task["task_id"]), "eventbanner0001."):
			banner = task
		case strings.HasPrefix(Str(task["task_id"]), "tutorialinfo0003."):
			tutorial = task
		}
	}
	if banner == nil || tutorial == nil {
		t.Fatalf("expected fixture image tasks are missing: %#v", tasks)
	}
	if banner["original_url"] != nil || banner["original_published"] != false ||
		banner["has_localized"] != true || tutorial["has_localized"] != false {
		t.Fatalf("image publication semantics are wrong: banner=%#v tutorial=%#v", banner, tutorial)
	}

	// Every generated bundle page must be reachable from its category index and
	// carry the same totals and line count.
	portal := decodeFile(t, output, "portal.json")
	for _, raw := range Arr(portal["categories"]) {
		category := Obj(raw)
		index := decodeFile(t, output, "catalogue/"+Str(category["id"])+".json")
		if Int(index["total_bundles"]) != Int(category["bundles"]) {
			t.Fatalf("%s index bundle count mismatch", Str(category["id"]))
		}
		indexTotal := 0
		indexFiles := 0
		for _, rawBundle := range Arr(index["bundles"]) {
			bundle := Obj(rawBundle)
			indexTotal += Int(bundle["total"])
			indexFiles += len(Arr(bundle["pages"]))
			for _, rawPage := range Arr(bundle["pages"]) {
				page := Obj(rawPage)
				pageFile := decodeFile(t, output, Str(page["file"]))
				if Int(pageFile["total_lines"]) != Int(page["total"]) ||
					len(Arr(pageFile["lines"])) != Int(pageFile["total_lines"]) {
					t.Fatalf("page %s totals do not match", Str(page["file"]))
				}
			}
		}
		categoryTotal := Int(category["total"])
		categoryFiles := Int(category["files"])
		if indexTotal != categoryTotal || indexFiles != categoryFiles {
			t.Fatalf("%s category index reconciliation failed: total=%d/%d files=%d/%d",
				Str(category["id"]), indexTotal, categoryTotal, indexFiles, categoryFiles)
		}
	}
}

func TestGeneratorFailureModes(t *testing.T) {
	t.Run("settings validation", func(t *testing.T) {
		base := DefaultSettings()
		base.AssetsRoot = fixtureRoot(t, "assets-repo")
		base.ClientRoot = fixtureRoot(t, "client-repo")
		base.Out = t.TempDir()
		base.GeneratedAt = fixtureGeneratedAt
		cases := map[string]func(Settings) Settings{
			"assets-repo": func(s Settings) Settings { s.AssetsRepo = "no-slash"; return s },
			"ref":         func(s Settings) Settings { s.Ref = "../main"; return s },
			"image-base":  func(s Settings) Settings { s.ImageBase = "ftp://example.com"; return s },
			"generated-at": func(s Settings) Settings {
				s.GeneratedAt = "not-a-date"
				return s
			},
			"out":      func(s Settings) Settings { s.Out = "   "; return s },
			"max-rows": func(s Settings) Settings { s.MaxRowsPerPage = "0"; return s },
		}
		for name, apply := range cases {
			bad := apply(base)
			_, err := Build(bad)
			var buildErr *BuildError
			if !errors.As(err, &buildErr) {
				t.Fatalf("%s: Build error = %v, want BuildError", name, err)
			}
		}
	})

	t.Run("malformed JSONL", func(t *testing.T) {
		root := t.TempDir()
		copyFixtureDir(t, filepath.Join(root, "assets-repo"), "assets-repo")
		file := filepath.Join(root, "assets-repo", "locales", "card", "card_episode_014mir_01.gtx.jsonl")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, append(raw, []byte("{ bad JSON\n")...), 0600); err != nil {
			t.Fatal(err)
		}
		settings := fixtureSettings(t)
		settings.AssetsRoot = filepath.Join(root, "assets-repo")
		settings.ClientRoot = ""
		settings.Out = t.TempDir()
		_, err = Build(settings)
		var buildErr *BuildError
		if !errors.As(err, &buildErr) || !strings.Contains(err.Error(), "JSON 解析失败") {
			t.Fatalf("malformed JSONL error = %v", err)
		}
	})

	t.Run("source hash", func(t *testing.T) {
		root := t.TempDir()
		copyFixtureDir(t, filepath.Join(root, "assets-repo"), "assets-repo")
		file := filepath.Join(root, "assets-repo", "locales", "story", "st_014mir_01.gtx.jsonl")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lines := bytes.Split(raw, []byte("\n"))
		if len(lines) == 0 || len(bytes.TrimSpace(lines[0])) == 0 {
			t.Fatal("fixture story file is empty")
		}
		var first Object
		if err := json.Unmarshal(lines[0], &first); err != nil {
			t.Fatalf("fixture row decode: %v", err)
		}
		first["source_sha256"] = strings.Repeat("0", 64)
		bad, err := json.Marshal(first)
		if err != nil {
			t.Fatal(err)
		}
		lines[0] = bad
		if err := os.WriteFile(file, bytes.Join(lines, []byte("\n")), 0600); err != nil {
			t.Fatal(err)
		}
		settings := fixtureSettings(t)
		settings.AssetsRoot = filepath.Join(root, "assets-repo")
		settings.ClientRoot = ""
		settings.Out = t.TempDir()
		_, err = Build(settings)
		var buildErr *BuildError
		if !errors.As(err, &buildErr) || !strings.Contains(err.Error(), "source_sha256") {
			t.Fatalf("source hash error = %v", err)
		}
	})

	t.Run("composite version", func(t *testing.T) {
		root := t.TempDir()
		copyFixtureDir(t, filepath.Join(root, "assets-repo"), "assets-repo")
		file := filepath.Join(root, "assets-repo", "locales", "story", "event_10001_01.gtx.jsonl")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lines := bytes.Split(raw, []byte("\n"))
		var first Object
		if err := json.Unmarshal(lines[0], &first); err != nil {
			t.Fatalf("fixture row decode: %v", err)
		}
		first["asset_version"] = "9.0.200+1077710"
		bad, err := json.Marshal(first)
		if err != nil {
			t.Fatal(err)
		}
		lines[0] = bad
		if err := os.WriteFile(file, bytes.Join(lines, []byte("\n")), 0600); err != nil {
			t.Fatal(err)
		}
		settings := fixtureSettings(t)
		settings.AssetsRoot = filepath.Join(root, "assets-repo")
		settings.ClientRoot = ""
		settings.Out = t.TempDir()
		_, err = Build(settings)
		var buildErr *BuildError
		if !errors.As(err, &buildErr) || !strings.Contains(err.Error(), "版本轴") {
			t.Fatalf("composite version error = %v", err)
		}
	})

	t.Run("no source roots", func(t *testing.T) {
		settings := DefaultSettings()
		settings.Out = t.TempDir()
		settings.GeneratedAt = fixtureGeneratedAt
		_, err := Build(settings)
		var buildErr *BuildError
		if !errors.As(err, &buildErr) {
			t.Fatalf("no-source error = %v, want BuildError", err)
		}
	})
}

func TestGeneratorDeterministicAndGeneratedAtBounded(t *testing.T) {
	first := buildFixture(t, Settings{})
	second := buildFixture(t, Settings{})
	for file, raw := range first.Files {
		if !reflect.DeepEqual(second.Files[file], raw) {
			t.Fatalf("output %s is not deterministic", file)
		}
	}
	moved := buildFixture(t, Settings{GeneratedAt: "2027-02-03T04:05:06Z"})
	for file, raw := range first.Files {
		if file == "portal.json" {
			continue
		}
		if !reflect.DeepEqual(moved.Files[file], raw) {
			t.Fatalf("output %s changed with generated_at", file)
		}
	}
	portal := decodeFile(t, moved, "portal.json")
	if Str(portal["generated_at"]) != "2027-02-03T04:05:06Z" {
		t.Fatalf("generated_at = %#v", portal["generated_at"])
	}
}

func copyFixtureDir(t *testing.T, destination, sourceName string) {
	t.Helper()
	source := fixtureRoot(t, sourceName)
	if err := os.MkdirAll(destination, 0700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(source, entry.Name())
		destinationPath := filepath.Join(destination, entry.Name())
		if entry.IsDir() {
			if err := copyDir(sourcePath, destinationPath); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := copyFile(sourcePath, destinationPath); err != nil {
			t.Fatal(err)
		}
	}
}

func copyDir(source, destination string) error {
	if err := os.MkdirAll(destination, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(source, entry.Name())
		destinationPath := filepath.Join(destination, entry.Name())
		if entry.IsDir() {
			if err := copyDir(sourcePath, destinationPath); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(sourcePath, destinationPath); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(source, destination string) error {
	raw, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return os.WriteFile(destination, raw, 0600)
}

func writeGeneratedTree(t *testing.T, root string, files map[string][]byte) {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatalf("create output directory for %s: %v", name, err)
		}
		if err := os.WriteFile(full, content, 0600); err != nil {
			t.Fatalf("write output %s: %v", name, err)
		}
	}
}
