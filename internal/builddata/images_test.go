package builddata

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const imageTestPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aGNcAAAAASUVORK5CYII="

type imageTestFixture struct {
	root    string
	payload Object
	index   Object
	png     []byte
	sha     string
}

func imageTestPNG(t *testing.T) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(imageTestPNGBase64)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func imageTestSHA(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func imageTestWrite(t *testing.T, root, relative string, raw []byte) string {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return filename
}

func imageTestWriteJSON(t *testing.T, root, relative string, value any) {
	t.Helper()
	raw, err := RenderDocument(value)
	if err != nil {
		t.Fatal(err)
	}
	imageTestWrite(t, root, relative, raw)
}

func imageTestRow(t *testing.T, index Object, taskID string) Object {
	t.Helper()
	for _, row := range Rows(index["tasks"]) {
		if Str(row["task_id"]) == taskID {
			return row
		}
	}
	t.Fatalf("missing image task %q", taskID)
	return nil
}

func imageTestCounts(t *testing.T, index Object) (Object, Object) {
	t.Helper()
	categories, ok := index["categories"].(map[string]any)
	if !ok {
		t.Fatalf("categories is not an object: %#v", index["categories"])
	}
	statuses, ok := index["statuses"].(map[string]any)
	if !ok {
		t.Fatalf("statuses is not an object: %#v", index["statuses"])
	}
	return categories, statuses
}

func newImageTestFixture(t *testing.T) imageTestFixture {
	t.Helper()
	root := t.TempDir()
	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	original := "images/original/event_0001_info/-9223372036854775807_info_00.png"
	tutorial := "images/original/tutorialinfo02/123_info_00.png"
	localized := "images/localized/event_0001_info/translated.png"
	for _, imagePath := range []string{original, tutorial, localized, "images/original/hitokoma_100/456.png"} {
		imageTestWrite(t, root, imagePath, png)
	}
	imageTestWriteJSON(t, root, "manifests/localization-coverage.json", Object{
		"asset_version": "1077750",
		"images": Object{"families": Object{
			"event_banners": Object{"missing_reviewed_bundles": []any{
				"event_0001_info.unity3d", "event_0002_info.unity3d", "event_0002_info.unity3d",
			}},
			"tutorial":    Object{"missing_reviewed_bundles": []any{"tutorialinfo02.unity3d"}},
			"ex4c":        Object{"missing_reviewed_bundles": []any{"ex4c00001.unity3d", "ex4c00001_thumb.unity3d"}},
			"talk_stamps": Object{"missing_reviewed_bundles": []any{"chat_stamp.unity3d"}},
			"new_family":  Object{"missing_reviewed_bundles": []any{"new_surface.unity3d"}},
		}},
	})
	payload := Object{"images": []any{
		Object{
			"id":           "event_0001_info.unity3d:-9223372036854775807",
			"bundle":       "event_0001_info.unity3d",
			"image_layout": "complete",
			"original": Object{
				"relative_path": strings.Replace(original, "original/", "original/original/", 1),
				"sha256":        sha,
			},
			"localized": Object{"relative_path": localized},
		},
		Object{
			"id":           "tutorialinfo02.unity3d:123",
			"bundle":       "tutorialinfo02.unity3d",
			"image_layout": "complete",
			"original":     Object{"relative_path": tutorial, "sha256": sha},
		},
		Object{"id": "plain", "bundle": "plain.unity3d", "needs_translation": false},
	}}
	index, err := BuildImageIndex(payload, ImageOptions{AssetsRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	return imageTestFixture{root: root, payload: payload, index: index, png: png, sha: sha}
}

func TestImageIndexMergeAndCounts(t *testing.T) {
	fixture := newImageTestFixture(t)
	index := fixture.index
	if got := Int(index["manifest_total"]); got != 3 {
		t.Fatalf("manifest_total = %d, want 3", got)
	}
	if got := Int(index["total"]); got != 9 {
		t.Fatalf("total = %d, want 9", got)
	}
	if got := Int(index["texture_count"]); got != 4 {
		t.Fatalf("texture_count = %d, want 4", got)
	}
	if got := Int(index["inventory_bundle_count"]); got != 4 {
		t.Fatalf("inventory_bundle_count = %d, want 4", got)
	}
	if got := Int(index["thumbnail_bundle_count"]); got != 1 {
		t.Fatalf("thumbnail_bundle_count = %d, want 1", got)
	}
	categories, statuses := imageTestCounts(t, index)
	for status, want := range map[string]int{
		"all": 9, "localized": 1, "original_only": 1, "pending": 5, "derived": 1, "not_needed": 1,
	} {
		if got := Int(statuses[status]); got != want {
			t.Errorf("statuses[%s] = %d, want %d", status, got, want)
		}
	}
	if got := Int(categories["comic"]); got != 2 {
		t.Errorf("categories.comic = %d, want 2", got)
	}
	if got := Int(categories["other"]); got != 2 {
		t.Errorf("categories.other = %d, want 2", got)
	}
	event := imageTestRow(t, index, "event_0001_info.unity3d:-9223372036854775807")
	if got := Str(event["original_path"]); got != "images/original/event_0001_info/-9223372036854775807_info_00.png" {
		t.Errorf("canonical original path = %q", got)
	}
	if !Truth(event["original_published"]) {
		t.Error("original was not published from the real file")
	}
	hitokoma := imageTestRow(t, index, "hitokoma_100.unity3d:456")
	if got := Num(hitokoma["width"]); got != 1 {
		t.Errorf("PNG width = %v, want 1", got)
	}
	if got := Num(hitokoma["height"]); got != 1 {
		t.Errorf("PNG height = %v, want 1", got)
	}
	thumb := imageTestRow(t, index, "ex4c00001_thumb.unity3d:inventory")
	if Str(thumb["status"]) != "derived" || Str(thumb["kind"]) != "bundle_thumbnail" ||
		Str(thumb["thumbnail_parent"]) != "ex4c00001.unity3d" {
		t.Fatalf("thumbnail inventory row = %#v", thumb)
	}
	coverage := Obj(index["coverage"])
	if got := Str(coverage["asset_version"]); got != "1077750" {
		t.Errorf("coverage.asset_version = %q", got)
	}
}

func TestImageOriginalPublicationAndHashChecks(t *testing.T) {
	fixture := newImageTestFixture(t)
	taskID := "event_0001_info.unity3d:-9223372036854775807"
	withBase, err := BuildImageIndex(fixture.payload, ImageOptions{
		AssetsRoot: fixture.root,
		ImageBase:  "https://cdn.example.com/base/",
	})
	if err != nil {
		t.Fatal(err)
	}
	row := imageTestRow(t, withBase, taskID)
	wantURL := "https://cdn.example.com/base/media/original/event_0001_info/-9223372036854775807_info_00.png"
	if got := Str(row["original_url"]); got != wantURL {
		t.Fatalf("original_url = %q, want %q", got, wantURL)
	}
	if got := ImageSrc(row); !strings.Contains(got, "media/localized/") {
		t.Fatalf("default ImageSrc = %q", got)
	}
	if got := ImageSrc(row, "original"); got != wantURL {
		t.Fatalf("original ImageSrc = %q, want %q", got, wantURL)
	}
	reference := OriginalReference(row)
	if !Truth(reference["published"]) || Str(reference["sha"]) != fixture.sha {
		t.Fatalf("published OriginalReference = %#v", reference)
	}

	withoutFiles, err := BuildImageIndex(fixture.payload, ImageOptions{})
	if err != nil {
		t.Fatal(err)
	}
	missing := imageTestRow(t, withoutFiles, taskID)
	if Truth(missing["original_url"]) || Truth(missing["original_published"]) {
		t.Fatalf("missing original was published: %#v", missing)
	}
	if !Truth(missing["localized_url"]) {
		t.Fatal("localized image should not depend on original publication")
	}
	if got := ImageSrc(missing, "original"); got != "" {
		t.Fatalf("missing original ImageSrc = %q", got)
	}
	missingReference := OriginalReference(missing)
	if Truth(missingReference["published"]) || Str(missingReference["sha"]) != fixture.sha {
		t.Fatalf("missing OriginalReference = %#v", missingReference)
	}

	changed := Obj(Clone(fixture.payload))
	first := Obj(Arr(changed["images"])[0])
	Obj(first["original"])["sha256"] = strings.Repeat("f", 64)
	if _, err := BuildImageIndex(changed, ImageOptions{AssetsRoot: fixture.root}); err == nil ||
		!strings.Contains(err.Error(), "原图哈希不一致") {
		t.Fatalf("expected original hash refusal, got %v", err)
	}
}

func TestImageWarningAndNoteProjection(t *testing.T) {
	warnings := []string{}
	notes := []string{}
	index, err := BuildImageIndex([]any{
		Object{
			"id": "dup.unity3d:1", "bundle": "event_0001.unity3d",
			"original": Object{"relative_path": "images/original/bad/../x.png", "sha256": strings.Repeat("f", 64)},
		},
		Object{"id": "dup.unity3d:1", "bundle": "event_0001.unity3d"},
		Object{"id": "original_only.unity3d:2", "bundle": "event_0001.unity3d"},
		Object{"id": "derived.unity3d:3", "bundle": "event_0001.unity3d", "status": "derived"},
	}, ImageOptions{Warnings: &warnings, Notes: &notes})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %#v, want unsafe-path and duplicate warnings", warnings)
	}
	if !strings.Contains(warnings[0], "路径非法") || !strings.Contains(warnings[1], "重复") {
		t.Fatalf("warning content = %#v", warnings)
	}
	if Int(index["manifest_total"]) != 3 {
		t.Fatalf("manifest_total = %d, want duplicate dropped to 3", Int(index["manifest_total"]))
	}
	_, statuses := imageTestCounts(t, index)
	if Int(statuses["original_only"]) != 2 || Int(statuses["derived"]) != 1 {
		t.Fatalf("status counts = %#v", statuses)
	}
	wantNotes := []string{
		"images: 2 个任务没有中文版文件，列为未汉化",
		"images: 1 个缩略图资源包由原图派生，不计入待翻译",
		"images: 未提供图片覆盖清单，无法列出尚未收录的资源包",
	}
	if fmt.Sprint(notes) != fmt.Sprint(wantNotes) {
		t.Fatalf("notes = %#v, want %#v", notes, wantNotes)
	}
}

func TestImagePathSafetyClassificationAndFilters(t *testing.T) {
	for _, unsafe := range []string{
		"images/original/../secret.png",
		"images/original//a.png",
		"images/original/a.png?x",
		"images/original/%2e%2e/x.png",
		`images/original/x\y.png`,
	} {
		if validImagePath(unsafe, "original") {
			t.Errorf("accepted unsafe path %q", unsafe)
		}
	}
	for bundle, want := range map[string]string{
		"ex4c00001.unity3d":                  "comic",
		"exwb1170001.unity3d":                "whiteboard",
		"hitokoma_100.unity3d":               "hitokoma",
		"mobile_talk_stamp_common_1.unity3d": "stamp",
		"igp_tutorial_info_100101.unity3d":   "tutorial",
		"specialeventinfo01.unity3d":         "tutorial",
		"event_0004_title.unity3d":           "title",
		"pinkyringstonesalesinfo01.unity3d":  "costume",
	} {
		if got := detectImageCategory(bundle); got != want {
			t.Errorf("detectImageCategory(%q) = %q, want %q", bundle, got, want)
		}
	}
	for bundle, want := range map[string]string{
		"ex4c00001_thumb.unity3d":          "ex4c00001.unity3d",
		"exwb2261231_thumb.unity3d":        "exwb2261231.unity3d",
		"hitokoma_99_thumb.unity3d":        "hitokoma_99.unity3d",
		"blog60002_thumb.unity3d":          "blog60002.unity3d",
		"titlebg_event_0001_thumb.unity3d": "titlebg_event_0001.unity3d",
		"event_0448_info_thumb.unity3d":    "event_0448_info.unity3d",
	} {
		if got := ThumbnailParent(bundle); got != want {
			t.Errorf("ThumbnailParent(%q) = %q, want %q", bundle, got, want)
		}
	}
	for _, bundle := range []string{"ex4c00001.unity3d", "chat_stamp.unity3d", "event_0448_info.unity3d", "ex4c00001_thumb.png", ""} {
		if got := ThumbnailParent(bundle); got != "" {
			t.Errorf("ThumbnailParent(%q) = %q, want empty", bundle, got)
		}
	}

	warnings := []string{}
	unsafePayload := []any{Object{
		"id":           "unsafe",
		"localized":    Object{"relative_path": "images/localized/../../secret.png"},
		"original":     Object{"relative_path": "images/original/../secret.png"},
		"distribution": Object{"url_template": "https://example.com/no-such-image.png"},
	}}
	result, err := BuildImageIndex(unsafePayload, ImageOptions{Warnings: &warnings})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %#v, want 2", warnings)
	}
	unsafe := imageTestRow(t, result, "unsafe")
	if Truth(unsafe["localized_url"]) || Truth(unsafe["original_url"]) || Str(unsafe["category"]) != "other" {
		t.Fatalf("unsafe task projection = %#v", unsafe)
	}

	fixture := newImageTestFixture(t)
	before := make([]string, 0)
	for _, row := range Rows(fixture.index["tasks"]) {
		before = append(before, Str(row["task_id"]))
	}
	rows := Rows(fixture.index["tasks"])
	if got := FilterImageTasks(rows, Object{
		"category": "tutorial", "status": "original_only", "original": "available",
		"keyword": "TUTORIALINFO02 info_00",
	}); len(got) != 1 || Str(got[0]["task_id"]) != "tutorialinfo02.unity3d:123" {
		t.Fatalf("filtered tutorial rows = %#v", got)
	}
	if got := FilterImageTasks(rows, Object{"status": "localized", "original": "missing"}); len(got) != 0 {
		t.Errorf("localized missing filter returned %d rows", len(got))
	}
	if got := FilterImageTasks(rows, Object{"status": "pending", "original": "missing"}); len(got) != 5 {
		t.Errorf("pending missing filter returned %d rows, want 5", len(got))
	}
	if got := FilterImageTasks(rows, Object{"status": "unlocalized"}); len(got) != 6 {
		t.Errorf("unlocalized filter returned %d rows, want 6", len(got))
	}
	if got := FilterImageTasks(rows, Object{"status": "derived"}); len(got) != 1 {
		t.Errorf("derived filter returned %d rows, want 1", len(got))
	}
	if got := FilterImageTasks(rows, Object{"keyword": "EX4C00001.UNITY3D", "status": "derived"}); len(got) != 1 || Str(got[0]["task_id"]) != "ex4c00001_thumb.unity3d:inventory" {
		t.Errorf("derived keyword filter = %#v", got)
	}
	if got := FilterImageTasks(rows, Object{"sort": "size"}); len(got) == 0 || Num(got[0]["width"]) != 1 {
		t.Errorf("size sort did not put width-1 row first: %#v", got)
	}
	after := make([]string, 0)
	for _, row := range Rows(fixture.index["tasks"]) {
		after = append(after, Str(row["task_id"]))
	}
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("filter mutated input order: before=%v after=%v", before, after)
	}
	if ImageStatus(Object{"has_localized": true}) != "localized" {
		t.Error("legacy localized status compatibility failed")
	}
}

func TestImageCompositionValidationAndProjection(t *testing.T) {
	value, err := SharedJSON("image-compositions.json")
	if err != nil {
		t.Fatal(err)
	}
	sources := Obj(Obj(value)["sources"])
	if len(sources) != 1108 {
		t.Fatalf("composition source count = %d, want 1108", len(sources))
	}
	keys := sortedObjectKeys(sources)
	if err := ValidateComposition(Obj(sources[keys[0]])); err != nil {
		t.Fatalf("valid composition rejected: %v", err)
	}
	invalid := Obj(Clone(Obj(sources[keys[0]])))
	regions := Arr(invalid["regions"])
	Obj(regions[0])["rect"].([]any)[0] = int64(-1)
	if err := ValidateComposition(invalid); err == nil || !strings.Contains(err.Error(), "越界") {
		t.Fatalf("bounds violation was accepted: %v", err)
	}
	if err := ValidateComposition(Object{
		"source_size": []any{512, 512}, "size": []any{999999, 999999}, "regions": []any{},
	}); err == nil || !strings.Contains(err.Error(), "合法尺寸") {
		t.Fatalf("empty composition was accepted: %v", err)
	}

	sourceSHA := "00182572c98717ac176efadf7597d59fd5b3220fa1832f9b2ca26799902f0558"
	index, err := BuildImageIndex([]any{Object{
		"id": "event:large-texture-id", "width": 512, "height": 512,
		"original":  Object{"sha256": sourceSHA},
		"localized": Object{"relative_path": "images/localized/event/translated.png"},
	}}, ImageOptions{})
	if err != nil {
		t.Fatal(err)
	}
	task := imageTestRow(t, index, "event:large-texture-id")
	if Num(task["width"]) != 576 || Num(task["height"]) != 324 {
		t.Fatalf("composed display dimensions = %v×%v", task["width"], task["height"])
	}
	if Num(task["texture_width"]) != 512 || Num(task["texture_height"]) != 512 {
		t.Fatalf("texture dimensions = %v×%v", task["texture_width"], task["texture_height"])
	}
	composedRegions := Arr(Obj(task["composition"])["regions"])
	if Str(Obj(composedRegions[1])["transform"]) != "rotate_ccw90" {
		t.Fatalf("second region transform = %#v", composedRegions[1])
	}
	if !ImageDisplayReady(task, "localized") || ImageDisplayReady(task, "original") {
		t.Fatal("composition display readiness is incorrect")
	}
}

func TestImageCompleteOriginalCatalog(t *testing.T) {
	root := t.TempDir()
	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	imagePath := "images/original/complete/shared.png"
	imageTestWrite(t, root, imagePath, png)
	imageTestWrite(t, root, "images/original/complete/orphan.png", png)
	catalog := Object{
		"schema_version": 1,
		"kind":           "source-complete-originals",
		"unresolved": []any{Object{
			"bundle": "ex4c00003.unity3d",
			"reason": "ValueError: Multiple Sprite atlas needs explicit complete-image grouping",
		}},
		"images": []any{
			Object{
				"task_id": "ex4c00001.unity3d:complete-comic", "bundle": "ex4c00001.unity3d",
				"status": "original_only", "image_layout": "complete",
				"dimensions": Object{"width": 1, "height": 1},
				"original":   Object{"relative_path": imagePath, "sha256": sha},
			},
			Object{
				"task_id": "ex4c00002.unity3d:complete-comic", "bundle": "ex4c00002.unity3d",
				"status": "original_only", "image_layout": "complete",
				"dimensions": Object{"width": 1, "height": 1},
				"original":   Object{"relative_path": imagePath, "sha256": sha},
			},
		},
	}
	imageTestWriteJSON(t, root, "manifests/image-originals.manifest.json", catalog)
	imageTestWriteJSON(t, root, "manifests/localization-coverage.json", Object{
		"images": Object{"families": Object{
			"comic": Object{"missing_reviewed_bundles": []any{
				"ex4c00001.unity3d", "ex4c00002.unity3d", "ex4c00003.unity3d",
			}},
		}},
	})
	index, err := BuildImageIndex([]any{}, ImageOptions{AssetsRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	if Int(index["manifest_total"]) != 0 || Int(index["texture_count"]) != 2 || Int(index["inventory_bundle_count"]) != 1 {
		t.Fatalf("complete-original counts = %#v", index)
	}
	_, statuses := imageTestCounts(t, index)
	if Int(statuses["original_only"]) != 2 {
		t.Fatalf("original_only = %d, want 2", Int(statuses["original_only"]))
	}
	issueRow := imageTestRow(t, index, "ex4c00003.unity3d:inventory")
	if !strings.Contains(Str(issueRow["original_issue"]), "额外图层") {
		t.Fatalf("unresolved issue mapping = %#v", issueRow)
	}
	if got := FilterImageTasks(Rows(index["tasks"]), Object{"status": "unlocalized", "original": "available"}); len(got) != 2 {
		t.Fatalf("published complete originals filter returned %d, want 2", len(got))
	}
	for _, row := range Rows(index["tasks"]) {
		if Truth(row["original_url"]) && (!ImageDisplayReady(row, "original") || Truth(row["has_localized"])) {
			t.Fatalf("complete original projection = %#v", row)
		}
	}

	badHash := Obj(Clone(catalog))
	Obj(Arr(badHash["images"])[0])["original"].(map[string]any)["sha256"] = strings.Repeat("f", 64)
	imageTestWriteJSON(t, root, "manifests/image-originals.manifest.json", badHash)
	if _, err := BuildImageIndex([]any{}, ImageOptions{AssetsRoot: root}); err == nil ||
		!strings.Contains(err.Error(), "哈希不一致") {
		t.Fatalf("complete-original hash mismatch was not rejected: %v", err)
	}

	missing := Obj(Clone(catalog))
	Obj(Arr(missing["images"])[0])["original"].(map[string]any)["relative_path"] = "images/original/missing.png"
	imageTestWriteJSON(t, root, "manifests/image-originals.manifest.json", missing)
	if _, err := BuildImageIndex([]any{}, ImageOptions{AssetsRoot: root}); err == nil ||
		!strings.Contains(err.Error(), "尚未发布") {
		t.Fatalf("missing complete original was not rejected: %v", err)
	}
}

func TestImageReviewAndSubmissionSourceBinding(t *testing.T) {
	root := t.TempDir()
	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	originalPath := "images/original/review_target/100.png"
	imageTestWrite(t, root, originalPath, png)
	payload := []any{Object{
		"id": "review_target.unity3d:100", "bundle": "review_target.unity3d",
		"dimensions": Object{"width": 1, "height": 1},
		"original":   Object{"relative_path": originalPath, "sha256": sha},
	}}
	review := Object{
		"schema_version": 1,
		"decisions": Object{
			"review_target.unity3d:100": Object{
				"status": "not_needed", "source_sha256": sha, "revision": "review-1",
			},
		},
	}
	imageTestWriteJSON(t, root, "manifests/image-review-decisions.json", review)
	index, err := BuildImageIndex(payload, ImageOptions{AssetsRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	row := imageTestRow(t, index, "review_target.unity3d:100")
	if Str(row["status"]) != "not_needed" || row["review_decision"] == nil {
		t.Fatalf("matching review was not applied: %#v", row)
	}
	Obj(Obj(review["decisions"])["review_target.unity3d:100"])["source_sha256"] = strings.Repeat("f", 64)
	imageTestWriteJSON(t, root, "manifests/image-review-decisions.json", review)
	stale, err := BuildImageIndex(payload, ImageOptions{AssetsRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	staleRow := imageTestRow(t, stale, "review_target.unity3d:100")
	if Str(staleRow["status"]) != "original_only" || staleRow["review_decision"] == nil {
		t.Fatalf("stale review projection = %#v", staleRow)
	}

	candidate := sha
	imageTestWrite(t, root, "images/submissions/"+candidate+".png", png)
	submission := Object{
		"schema_version": 1,
		"submissions": Object{
			"review_target.unity3d:100": Object{
				"status": "pending", "source_sha256": sha, "candidate_sha256": candidate,
				"path":  "images/submissions/" + candidate + ".png",
				"width": 1, "height": 1, "revision": "submission-1",
				"submitted_at": "2026-01-02T03:04:05Z", "note": "test",
			},
		},
	}
	imageTestWriteJSON(t, root, "manifests/image-submissions.json", submission)
	submitted, err := BuildImageIndex(payload, ImageOptions{AssetsRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	submittedRow := imageTestRow(t, submitted, "review_target.unity3d:100")
	if !Truth(submittedRow["submission"]) || !Truth(submittedRow["submission_url"]) ||
		ImageStatus(submittedRow) != "pending" {
		t.Fatalf("active submission projection = %#v", submittedRow)
	}

	Obj(Obj(submission["submissions"])["review_target.unity3d:100"])["source_sha256"] = strings.Repeat("f", 64)
	imageTestWriteJSON(t, root, "manifests/image-submissions.json", submission)
	if err := os.Remove(filepath.Join(root, "images", "submissions", candidate+".png")); err != nil {
		t.Fatal(err)
	}
	staleSubmission, err := BuildImageIndex(payload, ImageOptions{AssetsRoot: root})
	if err != nil {
		t.Fatalf("stale submission should not read its file: %v", err)
	}
	staleSubmissionRow := imageTestRow(t, staleSubmission, "review_target.unity3d:100")
	if staleSubmissionRow["submission_record"] == nil || Truth(staleSubmissionRow["submission"]) {
		t.Fatalf("stale submission projection = %#v", staleSubmissionRow)
	}

	differentCandidate := strings.Repeat("d", 64)
	imageTestWrite(t, root, "images/submissions/"+differentCandidate+".png", png)
	Obj(Obj(submission["submissions"])["review_target.unity3d:100"])["source_sha256"] = sha
	Obj(Obj(submission["submissions"])["review_target.unity3d:100"])["candidate_sha256"] = differentCandidate
	Obj(Obj(submission["submissions"])["review_target.unity3d:100"])["path"] = "images/submissions/" + differentCandidate + ".png"
	imageTestWriteJSON(t, root, "manifests/image-submissions.json", submission)
	if _, err := BuildImageIndex(payload, ImageOptions{AssetsRoot: root}); err == nil ||
		!strings.Contains(err.Error(), "投稿哈希不一致") {
		t.Fatalf("submission hash mismatch was not rejected: %v", err)
	}
	if err := ValidateImageReviews(Object{"schema_version": 1, "decisions": Object{
		"bad.unity3d:1": Object{"status": "not_needed", "source_sha256": sha, "revision": "bad_revision"},
	}}); err == nil {
		t.Fatal("malformed review revision was accepted")
	}
	if err := ValidateImageSubmissions(Object{"schema_version": 1, "submissions": Object{
		"bad.unity3d:1": Object{
			"status": "pending", "source_sha256": sha, "candidate_sha256": sha,
			"path": "images/submissions/" + sha + ".png", "width": 1, "height": 1,
			"revision": "r1", "submitted_at": "not-a-date", "note": "",
		},
	}}); err == nil {
		t.Fatal("malformed submission timestamp was accepted")
	}
}

func TestImageSubmissionJavascriptDateCompatibility(t *testing.T) {
	hash := strings.Repeat("a", 64)
	document := func(submittedAt string) Object {
		return Object{
			"schema_version": 1,
			"submissions": Object{
				"date_target.unity3d:1": Object{
					"status": "pending", "source_sha256": hash, "candidate_sha256": hash,
					"path": "images/submissions/" + hash + ".png", "width": 1, "height": 1,
					"revision": "date-1", "submitted_at": submittedAt, "note": "",
				},
			},
		}
	}

	// These accepted and rejected forms were checked against Date.parse in
	// Node v22.21.0 before adding the bounded Go equivalents.
	cases := []struct {
		name        string
		submittedAt string
		wantValid   bool
	}{
		{"year only", "2020", true},
		{"iso date only", "2020-01-02", true},
		{"iso non-padded date", "2020-1-2", true},
		{"space separated", "2020-01-01 00:00:00", true},
		{"space separated offset", "2020-01-01 00:00:00+09:00", true},
		{"iso compact offset", "2020-01-02T03:04:05+0900", true},
		{"rfc 1123", "Sun, 06 Nov 1994 08:49:37 GMT", true},
		{"rfc 850", "Sunday, 06-Nov-94 08:49:37 GMT", true},
		{"asctime", "Sun Nov  6 08:49:37 1994", true},
		{"asctime zone", "Sun Nov  6 08:49:37 1994 GMT", true},
		{"numeric month first", "01/02/2020", true},
		{"numeric month ranking", "12/31/2020", true},
		{"numeric normalized leap", "02/29/2019", true},
		{"numeric month first clock", "01/02/2020 03:04:05Z", true},
		{"numeric month first offset", "01/02/2020 03:04:05 +09:00", true},
		{"numeric year first", "2020/01/02", true},
		{"numeric year first clock", "2020/01/02 03:04:05", true},
		{"month first", "Jan 2, 2020", true},
		{"month first weekday", "Sun, Jan 2, 2020", true},
		{"month first no comma", "January 2 2020", true},
		{"day first month", "2 Jan 2020", true},
		{"year first month", "2020 Jan 2", true},
		{"month first zone", "Jan 2, 2020 03:04:05 GMT", true},
		{"month first offset", "Jan 2, 2020 03:04:05 +0900", true},
		{"normalized leap overflow", "2019-02-29", true},
		{"normalized day overflow", "2020-02-31", true},
		{"normalized midnight", "2020-01-01T24:00:00.000Z", true},
		{"empty", "", false},
		{"malformed", "not-a-date", false},
		{"invalid month", "2020-13-01", false},
		{"invalid day", "2020-02-32", false},
		{"zero day", "2020-01-00", false},
		{"invalid overflow clock", "2020-01-01T24:00:00.001Z", false},
		{"invalid minute", "2020-01-01T23:60:00Z", false},
		{"invalid offset", "2020-01-01T00:00:00+24:00", false},
		{"invalid numeric month", "13/01/2020", false},
		{"invalid day first numeric ranking", "31/12/2020", false},
		{"invalid numeric day", "01/32/2020", false},
		{"invalid numeric year first", "2020/13/01", false},
		{"invalid month name", "Sun, 06 Foo 1994 08:49:37 GMT", false},
		{"invalid rfc day", "Sun, 32 Nov 1994 08:49:37 GMT", false},
		{"invalid common day", "Feb 32 2020", false},
		{"ignored weekday", "Xxx, 06 Nov 1994 08:49:37 GMT", true},
		{"invalid zone", "Sun, 06 Nov 1994 08:49:37 XYZ", false},
		{"trailing junk", "2020-01-01 trailing", false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateImageSubmissions(document(test.submittedAt))
			if (err == nil) != test.wantValid {
				t.Fatalf("ValidateImageSubmissions(%q) error = %v, want valid=%t", test.submittedAt, err, test.wantValid)
			}
		})
	}
}

func TestImageMediaCopyDedupeAndRefusals(t *testing.T) {
	fixture := newImageTestFixture(t)
	mediaRoot := filepath.Join(t.TempDir(), "media")
	count, err := CopyImageMedia(fixture.root, fixture.index, mediaRoot, "")
	if err != nil {
		t.Fatal(err)
	}
	if count != 4 {
		t.Fatalf("copied media count = %d, want 4", count)
	}
	original := "images/original/event_0001_info/-9223372036854775807_info_00.png"
	copied, err := os.ReadFile(filepath.Join(mediaRoot, filepath.FromSlash(strings.TrimPrefix(original, "images/"))))
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(fixture.png) {
		t.Fatal("copied original bytes differ")
	}
	duplicate := Object{"tasks": []any{
		Object{"original_url": "media/original/a.png", "original_path": original},
		Object{"original_url": "media/original/a.png", "original_path": original},
	}}
	if got, err := CopyImageMedia(fixture.root, duplicate, filepath.Join(t.TempDir(), "dedupe"), ""); err != nil || got != 1 {
		t.Fatalf("media dedupe count=%d err=%v", got, err)
	}
	invalid := Object{"tasks": []any{Object{
		"original_url": "media/original/bad.png", "original_path": "images/original/../../bad.png",
	}}}
	if _, err := CopyImageMedia(fixture.root, invalid, filepath.Join(t.TempDir(), "invalid"), ""); err == nil ||
		!strings.Contains(err.Error(), "非法图片路径") {
		t.Fatalf("traversal media path was accepted: %v", err)
	}
	missing := Object{"tasks": []any{Object{
		"localized_url":  "media/localized/missing.png",
		"localized_path": "images/localized/missing.png",
	}}}
	if _, err := CopyImageMedia(fixture.root, missing, filepath.Join(t.TempDir(), "missing"), ""); err == nil {
		t.Fatal("missing localized media was accepted")
	}
	unusedExternalRoot := filepath.Join(t.TempDir(), "unused-external-root")
	if got, err := CopyImageMedia(fixture.root, fixture.index, filepath.Join(t.TempDir(), "unused-external"), unusedExternalRoot); err != nil || got != 4 {
		t.Fatalf("unused external root caused failure: count=%d err=%v", got, err)
	}
}

func TestImageExternalCompleteOriginalsRoot(t *testing.T) {
	assetsRoot := t.TempDir()
	cacheRoot := t.TempDir()
	png := imageTestPNG(t)
	sha := imageTestSHA(png)
	relative := "images/original/complete/" + sha + ".webp"
	imageTestWrite(t, cacheRoot, sha+".webp", png)
	imageTestWriteJSON(t, assetsRoot, "manifests/image-originals.manifest.json", Object{
		"schema_version": 1,
		"kind":           "source-complete-originals",
		"images": []any{Object{
			"task_id": "ex4c00001.unity3d:complete-comic", "bundle": "ex4c00001.unity3d",
			"status": "original_only", "image_layout": "complete",
			"dimensions": Object{"width": 1, "height": 1},
			"original":   Object{"relative_path": relative, "sha256": sha},
		}},
	})
	index, err := BuildImageIndex([]any{}, ImageOptions{
		AssetsRoot: assetsRoot, CompleteOriginalsRoot: cacheRoot,
	})
	if err != nil {
		t.Fatal(err)
	}
	row := imageTestRow(t, index, "ex4c00001.unity3d:complete-comic")
	if !ImageDisplayReady(row, "original") || !Truth(row["original_url"]) {
		t.Fatalf("external complete original not ready: %#v", row)
	}
	rendered, err := RenderDocument(index)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rendered), cacheRoot) {
		t.Fatal("absolute external cache path leaked into image index")
	}
	mediaRoot := t.TempDir()
	count, err := CopyImageMedia(assetsRoot, index, mediaRoot, cacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("external media count = %d, want 1", count)
	}
	copied, err := os.ReadFile(filepath.Join(mediaRoot, filepath.FromSlash(strings.TrimPrefix(relative, "images/"))))
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(png) {
		t.Fatal("external complete original bytes differ")
	}
	if _, err := CopyImageMedia(assetsRoot, index, t.TempDir(), filepath.Join(t.TempDir(), "missing-external-root")); err == nil {
		t.Fatal("referenced missing external root was accepted")
	}
}
