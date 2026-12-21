package builddata

import (
	"encoding/base64"
	"reflect"
	"testing"
)

func libraryBundleForTest(bundle, file, category string, rows ...Object) Bundle {
	return Bundle{
		Record: Object{
			"bundle":           bundle,
			"file":             file,
			"category":         category,
			"channel":          "assets",
			"page":             1,
			"first_index":      1,
			"reading_category": category,
		},
		Rows: rows,
	}
}

func parseLibraryOutputForTest(t *testing.T, files map[string][]byte, name string) Object {
	t.Helper()
	raw, exists := files[name]
	if !exists {
		t.Fatalf("missing output %s", name)
	}
	value, err := Decode(raw)
	if err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return Obj(value)
}

func stringArrayForTest(value any) []string {
	rows := Arr(value)
	result := make([]string, 0, len(rows))
	for _, row := range rows {
		result = append(result, Str(row))
	}
	return result
}

func TestLibraryDecorateTopicsAndIdolStories(t *testing.T) {
	metadata := metadataForG2Test(t)
	metadata.Speakers["20axxx"] = Object{"name_ja": "not a guest", "name_zh": "not a guest"}
	if _, exists := libraryPeople(metadata)["20axxx"]; exists {
		t.Fatal("guest speaker identity must require a numeric third code character")
	}
	mirai := metadata.IdolMap["014mir"]
	guest := Object{"code": "201xxx", "id": 0, "name_ja": "詩花", "name_zh": "詩花", "type": "Guest"}
	intro := libraryBundleForTest(
		"event_0371_story_intro_jp.gtx",
		"bundles/event_story/event_0371_story_intro.json",
		"event_story",
		Object{"item_key": "event_0371_story_intro_title", "source": "創刊50周年",
			"translation": "《Little Candy》迎来了创刊50周年", "version": 1, "idol": mirai},
		Object{"item_key": "event_0371_story_intro_synopsis", "source": "あらすじ",
			"translation": "纪念简介", "version": 1},
		Object{"item_key": "event_0371_story_intro_1", "source": "台詞", "translation": "台词", "idol": guest},
	)
	chapter10 := libraryBundleForTest(
		"event_0371_story_10_jp.gtx",
		"bundles/event_story/event_0371_story_10.json",
		"event_story",
		Object{"item_key": "event_0371_story_10_title", "source": "第十章", "translation": "第十章", "version": 1, "idol": mirai},
	)
	chapter2 := libraryBundleForTest(
		"event_0371_story_2_jp.gtx",
		"bundles/event_story/event_0371_story_02.json",
		"event_story",
		Object{"item_key": "event_0371_story_2_title", "source": "第二章", "translation": "第二章", "version": 1, "idol": mirai},
	)
	chat := libraryBundleForTest(
		"event_0371_story_chat_jp.gtx",
		"bundles/event_chat/event_0371_story_chat.json",
		"event_chat",
		Object{"item_key": "event_0371_story_chat_title", "source": "短信", "translation": "短信", "idol": mirai},
	)
	bundles := []Bundle{chapter10, chapter2, intro, chat}
	metadata.DecorateLibraryBundles(bundles)

	if Str(intro.Record["title"].(Object)["name_zh"]) != "《Little Candy》迎来了创刊50周年" {
		t.Fatalf("title was not decorated: %#v", intro.Record["title"])
	}
	if got := stringArrayForTest(intro.Record["participants"]); !reflect.DeepEqual(got, []string{"014mir", "201xxx"}) {
		t.Fatalf("participants = %v", got)
	}
	if Str(intro.Record["summary"]) != "纪念简介" {
		t.Fatalf("summary = %q", Str(intro.Record["summary"]))
	}
	introTopic := Obj(intro.Record["topic"])
	if Str(introTopic["id"]) != "event-0371" || Str(introTopic["kind"]) != "anniversary" ||
		Str(introTopic["label"]) != "Little Candy · 50 周年纪念" {
		t.Fatalf("event anniversary topic = %#v", introTopic)
	}

	main := libraryBundleForTest(
		"main_intro_002_jp.gtx",
		"bundles/system_ui/main_intro_002.json",
		"system_ui",
		Object{"item_key": "main_intro_002_title", "source": "始まり", "translation": "开始", "idol": mirai},
	)
	metadata.DecorateLibraryBundles([]Bundle{main})
	if Str(main.Record["reading_category"]) != "main_commu" || Str(Obj(main.Record["topic"])["kind"]) != "main" {
		t.Fatalf("main reading category/topic = %#v", main.Record)
	}

	files := map[string][]byte{}
	entries := []Object{main.Record, chapter2.Record, chapter10.Record, intro.Record, chat.Record}
	if err := metadata.EmitLibrary(files, entries); err != nil {
		t.Fatalf("EmitLibrary: %v", err)
	}
	topic := parseLibraryOutputForTest(t, files, "library/topics/event-0371.json")
	chapters := Rows(topic["chapters"])
	if len(chapters) != 3 || Str(chapters[0]["bundle"]) != "event_0371_story_intro_jp.gtx" ||
		Str(chapters[1]["bundle"]) != "event_0371_story_2_jp.gtx" ||
		Str(chapters[2]["bundle"]) != "event_0371_story_10_jp.gtx" {
		t.Fatalf("topic chapter order = %#v", chapters)
	}
	if !Truth(topic["continuous"]) || len(Rows(topic["related"])) != 1 ||
		Str(Rows(topic["related"])[0]["bundle"]) != "event_0371_story_chat_jp.gtx" {
		t.Fatalf("topic continuous/related = %#v", topic)
	}
	index := parseLibraryOutputForTest(t, files, "library/index.json")
	idols := Rows(index["idols"])
	if len(idols) != 56 {
		t.Fatalf("idol index should include 52 regular and 4 guests, got %d", len(idols))
	}
	if _, exists := files["library/idols/014mir.json"]; !exists {
		t.Fatal("regular idol page missing")
	}
	guestPage := parseLibraryOutputForTest(t, files, "library/idols/201xxx.json")
	if len(Rows(guestPage["stories"])) != 1 {
		t.Fatalf("guest story index = %#v", guestPage["stories"])
	}
	if songs, ok := guestPage["songs"].([]any); !ok || songs == nil || len(songs) != 0 {
		t.Fatalf("missing relatedSongs must be an empty array, got %#v", guestPage["songs"])
	}
	mainTopic := parseLibraryOutputForTest(t, files, "library/topics/main-002.json")
	if Str(Rows(mainTopic["chapters"])[0]["title"].(Object)["name_zh"]) != "开始" {
		t.Fatalf("main topic title = %#v", mainTopic)
	}
}

func TestLibrarySongGroupsKeepVersionCasts(t *testing.T) {
	metadata := metadataForG2Test(t)
	mirai := metadata.IdolMap["014mir"]
	shizuka := metadata.IdolMap["015siz"]
	updatedMirai := Obj(Clone(mirai))
	updatedMirai["name_ja"] = "更新后的春日未来"
	base := Object{
		"bundle": "scrobj_future.unity3d", "base": "scrobj_future",
		"file": "bundles/lyrics/scrobj_future.json", "category": "lyrics",
		"reading_category": "lyrics", "channel": "assets",
		"title": Object{"name_ja": "未来", "name_zh": "未来之歌"},
		"song": Object{"mst_song_id": 14, "name_ja": "未来", "canonical_key": "future",
			"variant_of": nil, "default_singer_ids": []any{14},
			"default_singers": []any{mirai}},
		"total": 3, "translated": 2, "untranslated": 1, "pending": 0, "not_needed": 0,
	}
	variant := Clone(base).(Object)
	variant["bundle"] = "scrobj_future_alt.unity3d"
	variant["base"] = "scrobj_future_alt"
	variant["file"] = "bundles/lyrics/scrobj_future_alt.json"
	variant["song"] = Object{"mst_song_id": 14, "name_ja": "未来", "canonical_key": "future",
		"variant_of": "future", "default_singer_ids": []any{15, 14},
		"default_singers": []any{shizuka, updatedMirai}}
	variant["total"] = 4
	variant["translated"] = 1
	variant["untranslated"] = 3

	files := map[string][]byte{}
	if err := metadata.EmitLibrary(files, []Object{variant, base}); err != nil {
		t.Fatalf("EmitLibrary: %v", err)
	}
	page := parseLibraryOutputForTest(t, files, "library/idols/014mir.json")
	songs := Rows(page["songs"])
	if len(songs) != 1 {
		t.Fatalf("song groups = %d", len(songs))
	}
	group := songs[0]
	if Int(group["total"]) != 7 ||
		Int(group["translated"]) != 3 || Int(group["untranslated"]) != 4 {
		t.Fatalf("group totals = %#v", group)
	}
	if Str(group["label"]) != "未来之歌" {
		t.Fatalf("group label = %q", Str(group["label"]))
	}
	versions := Rows(group["versions"])
	if len(versions) != 2 || Str(versions[0]["bundle"]) != "scrobj_future.unity3d" ||
		Str(Obj(versions[1]["song"])["variant_of"]) != "future" {
		t.Fatalf("version order/relationship = %#v", versions)
	}
	if got := stringArrayForTest(compactSingerCodes(Obj(group["song"])["default_singers"])); !reflect.DeepEqual(got, []string{"014mir", "015siz"}) {
		t.Fatalf("group cast union = %v", got)
	}
	if got := Str(Rows(Obj(group["song"])["default_singers"])[0]["name_ja"]); got != "更新后的春日未来" {
		t.Fatalf("group cast must retain the latest singer profile, got %q", got)
	}
	if got := singerIDsForTest(Obj(group["song"])); !reflect.DeepEqual(got, []int{14}) {
		t.Fatalf("group default_singer_ids must remain primary ids, got %v", got)
	}
	if got := singerIDsForTest(Obj(versions[1]["song"])); !reflect.DeepEqual(got, []int{15, 14}) {
		t.Fatalf("variant version cast changed: %v", got)
	}

	unknown := Object{
		"bundle": "scrobj_unknown.unity3d", "base": "scrobj_unknown",
		"file": "bundles/lyrics/scrobj_unknown.json", "category": "lyrics",
		"channel": "assets",
	}
	if label := readableLibraryLabel(unknown); label != "曲名待确认（scrobj_unknown）" {
		t.Fatalf("missing-title label = %q", label)
	}
}

func compactSingerCodes(value any) []any {
	result := make([]any, 0)
	for _, singer := range Rows(value) {
		result = append(result, Str(singer["code"]))
	}
	return result
}

func decodeBloomSetForTest(t *testing.T, encoded string) []int {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode bloom: %v", err)
	}
	if len(raw) != searchBloomBytes {
		t.Fatalf("bloom length = %d", len(raw))
	}
	result := make([]int, 0)
	for byteIndex, value := range raw {
		for bit := 0; bit < 8; bit++ {
			if value&(1<<bit) != 0 {
				result = append(result, byteIndex*8+bit)
			}
		}
	}
	return result
}

func TestSearchShardDefinitionsOrderAndBloom(t *testing.T) {
	metadata := metadataForG2Test(t)
	mirai := metadata.IdolMap["014mir"]
	lyrics2 := libraryBundleForTest(
		"source_lyrics_2", "bundles/lyrics/part-2.json", "lyrics",
		Object{"item_key": "1", "source": "<b>Ａ</b>  B", "translation": "未来 😀",
			"status": "accepted", "idol": mirai},
		Object{"item_key": "2", "source": "二行目", "translation": "第二行",
			"status": "accepted", "idol": mirai},
	)
	lyrics2.Record["first_index"] = 3
	lyrics10 := libraryBundleForTest(
		"source_lyrics_10", "bundles/lyrics/part-10.json", "lyrics",
		Object{"item_key": "10", "source": "十行目", "translation": "第十行",
			"status": "untranslated", "idol": mirai},
	)
	story := libraryBundleForTest(
		"event_0001_story_intro_jp.gtx", "bundles/event_story/event-1.json", "event_story",
		Object{"item_key": "intro", "source": "はじめ", "translation": "开始",
			"status": "accepted", "idol": mirai},
	)
	story.Record["reading_category"] = "story"
	story.Record["page"] = 2

	entries := []Object{
		{
			"bundle": "source_lyrics_2", "file": "bundles/lyrics/part-2.json",
			"category": "lyrics", "reading_category": "lyrics", "channel": "assets",
			"title": Object{"name_ja": "未来", "name_zh": "未来之歌"},
			"song":  Object{"name_ja": "未来", "default_singers": []any{mirai}},
		},
		{
			"bundle": "source_lyrics_10", "file": "bundles/lyrics/part-10.json",
			"category": "lyrics", "reading_category": "lyrics", "channel": "assets",
			"title": Object{"name_ja": "十", "name_zh": "第十首"},
			"song":  Object{"name_ja": "十", "default_singers": []any{mirai}},
		},
		{
			"bundle": "event_0001_story_intro_jp.gtx", "file": "bundles/event_story/event-1.json",
			"category": "event_story", "reading_category": "story", "channel": "assets",
			"title":        Object{"name_ja": "序章", "name_zh": "序章"},
			"participants": []string{"014mir", "201xxx"},
		},
	}
	bundles := []Bundle{story, lyrics10, lyrics2}
	originalFirst := bundles[0].Record["bundle"]
	files := map[string][]byte{}
	if err := metadata.EmitSearch(files, bundles, entries, 2); err != nil {
		t.Fatalf("EmitSearch: %v", err)
	}
	if Str(bundles[0].Record["bundle"]) != Str(originalFirst) {
		t.Fatal("EmitSearch mutated caller bundle order")
	}
	manifest := parseLibraryOutputForTest(t, files, "search/index.json")
	shards := Rows(manifest["shards"])
	if Int(manifest["total"]) != 4 || len(shards) != 3 {
		t.Fatalf("search manifest = %#v", manifest)
	}
	if Str(shards[0]["file"]) != "search/part-0001.json" || Str(shards[0]["category"]) != "lyrics" ||
		Int(shards[0]["count"]) != 2 || Str(shards[1]["category"]) != "lyrics" ||
		Str(shards[2]["category"]) != "story" {
		t.Fatalf("shard boundaries = %#v", shards)
	}

	first := parseLibraryOutputForTest(t, files, "search/part-0001.json")
	definitions := Arr(first["files"])
	rows := Arr(first["rows"])
	if len(definitions) != 1 || len(rows) != 2 {
		t.Fatalf("first shard shape = %#v", first)
	}
	definition := Arr(definitions[0])
	if Str(definition[0]) != "bundles/lyrics/part-2.json" || Str(definition[1]) != "lyrics" ||
		Str(definition[2]) != "未来之歌" || Int(definition[3]) != 1 {
		t.Fatalf("definition = %#v", definition)
	}
	if got := stringArrayForTest(definition[4]); !reflect.DeepEqual(got, []string{"014mir"}) {
		t.Fatalf("definition cast = %v", got)
	}
	firstRow := Arr(rows[0])
	if Int(firstRow[0]) != 0 || Int(firstRow[1]) != 3 || Str(firstRow[2]) != "1" ||
		Str(firstRow[3]) != "<b>Ａ</b>  B" || Str(firstRow[4]) != "未来 😀" ||
		Str(firstRow[5]) != "accepted" || Str(firstRow[6]) != "014mir" {
		t.Fatalf("first row = %#v", firstRow)
	}
	storyShard := parseLibraryOutputForTest(t, files, "search/part-0003.json")
	storyDefinition := Arr(Arr(storyShard["files"])[0])
	if Int(storyDefinition[3]) != 2 {
		t.Fatalf("story page default = %#v", storyDefinition)
	}
	if got := stringArrayForTest(storyDefinition[4]); !reflect.DeepEqual(got, []string{"014mir", "201xxx"}) {
		t.Fatalf("story participants = %v", got)
	}

	expectedBloom := []int{
		10909, 29677, 30349, 49480, 62861, 89308, 91606, 93063, 93690,
		93823, 95471, 97532, 121831, 130220, 136637, 198832, 205078,
		205145, 209106, 212240, 212252, 214556, 214621, 214622, 229409,
		230879, 232956, 234568, 237714, 248418, 249456, 249976, 250752,
		255232, 260763, 261166,
	}
	if got := decodeBloomSetForTest(t, Str(shards[0]["bloom"])); !reflect.DeepEqual(got, expectedBloom) {
		t.Fatalf("Bloom set differs from JavaScript UTF-16 FNV implementation:\n got=%v\nwant=%v", got, expectedBloom)
	}
	if got := normalizeSearchText("<B>Ａ</B>\u00a0 B"); got != "a b" {
		t.Fatalf("NFKC/tag/whitespace normalization = %q", got)
	}
	if got := normalizeSearchText("a\u0085b"); got != "a\u0085b" {
		t.Fatalf("JavaScript whitespace semantics changed for U+0085: %q", got)
	}

	missing := map[string][]byte{}
	if err := metadata.EmitSearch(missing, []Bundle{lyrics2}, nil, 10); err == nil {
		t.Fatal("search emission must reject a missing catalogue entry")
	}
}

func TestSearchMissingPeopleUsesEmptyArray(t *testing.T) {
	metadata := metadataForG2Test(t)
	bundle := libraryBundleForTest(
		"ui_common.gtx", "bundles/system_ui/ui_common.json", "system_ui",
		Object{
			"item_key": "ui_common_0001", "source": "タイトル",
			"translation": "标题", "status": "accepted",
		},
	)
	entry := Object{
		"bundle": "ui_common.gtx", "file": "bundles/system_ui/ui_common.json",
		"category": "system_ui", "reading_category": "system_ui", "channel": "assets",
		"title": Object{"name_ja": "タイトル", "name_zh": "标题"},
	}
	files := map[string][]byte{}
	if err := metadata.EmitSearch(files, []Bundle{bundle}, []Object{entry}, 10); err != nil {
		t.Fatalf("EmitSearch: %v", err)
	}
	shard := parseLibraryOutputForTest(t, files, "search/part-0001.json")
	definition := Arr(Arr(shard["files"])[0])
	if people, ok := definition[4].([]any); !ok || people == nil || len(people) != 0 {
		t.Fatalf("missing singers/participants must be an empty array, got %#v", definition[4])
	}
}
