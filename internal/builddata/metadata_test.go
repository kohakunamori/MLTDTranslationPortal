package builddata

import (
	"reflect"
	"testing"
)

func metadataForG2Test(t *testing.T) *Metadata {
	t.Helper()
	metadata, err := NewMetadata()
	if err != nil {
		t.Fatalf("NewMetadata: %v", err)
	}
	return metadata
}

func singerIDsForTest(value Object) []int {
	ids := make([]int, 0)
	for _, raw := range Arr(value["default_singer_ids"]) {
		ids = append(ids, Int(raw))
	}
	return ids
}

func TestMetadataTaxonomyIdentityAndPaths(t *testing.T) {
	metadata := metadataForG2Test(t)
	if len(metadata.CategoryRules) != 15 || len(metadata.CategoryOrder) != 15 {
		t.Fatalf("unexpected category counts: rules=%d order=%d", len(metadata.CategoryRules), len(metadata.CategoryOrder))
	}
	if metadata.CategoryOrder[0] != "lyrics" || metadata.CategoryOrder[14] != "system_ui" {
		t.Fatalf("category order changed: %v", metadata.CategoryOrder)
	}
	if metadata.DomainOrder[0] != "lyrics" || metadata.DomainOrder[5] != "system" {
		t.Fatalf("domain order changed: %v", metadata.DomainOrder)
	}

	categories := []struct {
		bundle, itemKey, want string
	}{
		{"scrobj_smile1.unity3d", "", "lyrics"},
		{"event_0004_story_intro.unity3d", "", "event_story"},
		{"event_0004_story_intro.unity3d", "chat_001", "event_chat"},
		{"special_0004_anniversary_01.unity3d", "", "special_commu"},
		{"ST_jp.gtx", "", "main_commu"},
		{"card_episode_001", "", "card_episode"},
		{"card_blst_001", "", "card_blog"},
		{"CM_jp.gtx", "", "theater_comm"},
		{"MB_jp.gtx", "", "message_board"},
		{"liveresult_001", "", "live_result"},
		{"lbonus_001", "", "login_bonus"},
		{"birth_bdl001", "", "birth_live"},
		{"birth_ent001", "", "birth_greet"},
		{"unknown_resource", "", "system_ui"},
	}
	for _, test := range categories {
		if got := metadata.CategoryID(test.bundle, test.itemKey); got != test.want {
			t.Errorf("CategoryID(%q, %q) = %q, want %q", test.bundle, test.itemKey, got, test.want)
		}
	}

	paths := []struct {
		bundle, itemKey, want string
	}{
		{"scrobj_smile1.UNITY3D", "", "lyrics/songs/scrobj_smile1.jsonl"},
		{"event_0004_story_intro.unity3d", "chat", "locales/story/event_0004_story_intro.jsonl"},
		{"birth_bdl001.unity3d", "", "locales/birth/birth_bdl001.jsonl"},
		{"MD_jp.gtx", "", "locales/master/MD_jp.gtx.jsonl"},
		{"", "", ""},
		{"a/b.unity3d", "", ""},
		{`a\b.unity3d`, "", ""},
	}
	for _, test := range paths {
		if got := metadata.UpstreamPathForBundle(test.bundle, test.itemKey); got != test.want {
			t.Errorf("UpstreamPathForBundle(%q, %q) = %q, want %q", test.bundle, test.itemKey, got, test.want)
		}
	}

	images := map[string]string{
		"ex4c001":              "comic",
		"exwb001":              "whiteboard",
		"hitokoma001":          "hitokoma",
		"stamp001":             "stamp",
		"foo_title-banner":     "title",
		"tutorialinfo08":       "tutorial",
		"specialeventinfo0001": "tutorial",
		"costumesalesinfo0014": "costume",
		"event_0015_info":      "event",
		"unknown":              "",
	}
	for bundle, want := range images {
		if got := metadata.DetectImageCategory(bundle); got != want {
			t.Errorf("DetectImageCategory(%q) = %q, want %q", bundle, got, want)
		}
	}
}

func TestMetadataDetectIdolPrecedenceAndGuests(t *testing.T) {
	metadata := metadataForG2Test(t)
	official := metadata.DetectIdol("birth_010_015siz_01.unity3d", "event_010_story_01_014mir", "")
	if official == nil || Str(official["code"]) != "014mir" || Int(official["id"]) != 14 {
		t.Fatalf("item-key idol precedence failed: %#v", official)
	}
	upper := metadata.DetectIdol("", "prefixX014MIR_tail", "")
	if upper == nil || Str(upper["code"]) != "014mir" {
		t.Fatalf("case-insensitive item-key idol failed: %#v", upper)
	}
	guest := metadata.DetectIdol("", "line_201xxx_001", "")
	if guest == nil || Str(guest["code"]) != "201xxx" || Int(guest["id"]) != 0 ||
		Str(guest["type"]) != "Guest" || Str(guest["color"]) != "#666666" {
		t.Fatalf("guest idol failed: %#v", guest)
	}
	fromBundle := metadata.DetectIdol("birth_001_015siz_01_greet", "", "")
	if fromBundle == nil || Str(fromBundle["code"]) != "015siz" {
		t.Fatalf("bundle idol failed: %#v", fromBundle)
	}
	if got := metadata.DetectIdol("plain", "no identity", ""); got != nil {
		t.Fatalf("unknown idol must stay nil, got %#v", got)
	}

	guest["name_ja"] = "mutated"
	again := metadata.DetectIdol("", "line_201xxx_001", "")
	if Str(again["name_ja"]) == "mutated" {
		t.Fatal("DetectIdol returned shared mutable guest data")
	}
}

func TestMetadataSongResolverCastAndValidation(t *testing.T) {
	metadata := metadataForG2Test(t)
	details := Object{
		"songs": Object{
			"future": Object{"name_ja": "New song", "mst_song_id": 9998, "type": "Fairy"},
			"stknkk": Object{"name_ja": "Updated Japanese title"},
		},
		"variants": Object{
			"future+": "future",
			"flyer+":  "stknkk",
		},
		"default_singers": Object{
			"future":  []any{14},
			"future+": []any{15},
			"hapipi":  []any{18},
		},
	}
	resolve, err := metadata.NewSongResolver(details)
	if err != nil {
		t.Fatalf("NewSongResolver: %v", err)
	}

	future := resolve("scrobj_future.unity3d")
	if Str(future["name_ja"]) != "New song" || Int(future["mst_song_id"]) != 9998 ||
		Str(future["type"]) != "Fairy" || Str(future["canonical_key"]) != "future" || future["variant_of"] != nil {
		t.Fatalf("direct captured song failed: %#v", future)
	}
	if got := singerIDsForTest(future); !reflect.DeepEqual(got, []int{14}) {
		t.Fatalf("direct cast = %v", got)
	}

	variant := resolve("SCROBJ_FUTURE+.UNITY3D")
	if Str(variant["canonical_key"]) != "future" || Str(variant["variant_of"]) != "future" ||
		Str(variant["name_ja"]) != "New song" {
		t.Fatalf("captured variant failed: %#v", variant)
	}
	if got := singerIDsForTest(variant); !reflect.DeepEqual(got, []int{15}) {
		t.Fatalf("variant cast must stay version-specific, got %v", got)
	}

	renamed := resolve("scrobj_stknkk.unity3d")
	if Str(renamed["name_ja"]) != "Updated Japanese title" || Str(renamed["name_zh"]) != "美妙的奇迹" {
		t.Fatalf("captured name merge failed: %#v", renamed)
	}
	overridden := resolve("scrobj_flyer+.unity3d")
	if Str(overridden["canonical_key"]) != "flyers" {
		t.Fatalf("built-in variant override must win: %#v", overridden)
	}
	if got := singerIDsForTest(overridden); len(got) != 0 {
		t.Fatalf("unknown variant must not borrow parent cast: %v", got)
	}
	guestSong := resolve("scrobj_alstar.unity3d")
	if got := singerIDsForTest(guestSong); len(got) != 0 {
		t.Fatalf("custom details must not inherit the bundled cast: %v", got)
	}
	hapipi := resolve("scrobj_hapipi.unity3d")
	if got := singerIDsForTest(hapipi); !reflect.DeepEqual(got, []int{18}) {
		t.Fatalf("captured cast must supersede curated fallback: %v", got)
	}

	Rows(future["default_singers"])[0]["name_ja"] = "mutated"
	freshFuture := resolve("scrobj_future.unity3d")
	if Str(Rows(freshFuture["default_singers"])[0]["name_ja"]) == "mutated" {
		t.Fatal("song resolver returned shared mutable singer data")
	}

	defaultResolve, err := metadata.NewSongResolver(nil)
	if err != nil {
		t.Fatalf("default NewSongResolver: %v", err)
	}
	yoruak := defaultResolve("scrobj_yoruak.unity3d")
	if Str(yoruak["name_ja"]) != "夜と、明かりと。" || Int(yoruak["mst_song_id"]) != 452 {
		t.Fatalf("shared song variants were not loaded: %#v", yoruak)
	}
	defaultGuest := defaultResolve("scrobj_alstar.unity3d")
	if got := singerIDsForTest(defaultGuest); !reflect.DeepEqual(got, []int{202, 201}) {
		t.Fatalf("guest cast order changed: %v", got)
	}
	if guests := Rows(defaultGuest["default_singers"]); len(guests) != 2 || Str(guests[0]["type"]) != "Guest" {
		t.Fatalf("guest records missing: %#v", guests)
	}

	if _, err := metadata.NewSongResolver(Object{
		"songs": Object{"broken": Object{"name_ja": "   "}},
	}); err == nil {
		t.Fatal("missing formal title must fail")
	}
	if _, err := metadata.NewSongResolver(Object{
		"songs": Object{"broken": Object{"name_ja": "\ufeff"}},
	}); err == nil {
		t.Fatal("JavaScript-trimmed formal title must fail")
	}
	if _, err := metadata.NewSongResolver(Object{
		"variants": Object{"broken": "missing"},
	}); err == nil {
		t.Fatal("unknown variant parent must fail")
	}
	if _, err := metadata.NewSongResolver(Object{
		"variants": "not-an-object",
	}); err == nil {
		t.Fatal("malformed variant map must fail")
	}
	if _, err := metadata.NewSongResolver(Object{
		"default_singers": "not-an-object",
	}); err == nil {
		t.Fatal("malformed cast map must fail")
	}
	if _, err := metadata.NewSongResolver(Object{
		"default_singers": Object{"future": 14},
	}); err == nil {
		t.Fatal("malformed cast array must fail")
	}

	withUnknownSinger := Clone(details).(Object)
	Obj(withUnknownSinger["default_singers"])["future"] = []any{14, 999, "14"}
	resolveUnknown, err := metadata.NewSongResolver(withUnknownSinger)
	if err != nil {
		t.Fatalf("NewSongResolver with unresolved singer: %v", err)
	}
	futureWithUnknown := resolveUnknown("scrobj_future.unity3d")
	if got := Arr(futureWithUnknown["default_singer_ids"]); !reflect.DeepEqual(got, []any{14, 999, "14"}) {
		t.Fatalf("declared singer IDs changed: %v", got)
	}
	if got := Rows(futureWithUnknown["default_singers"]); len(got) != 1 || Str(got[0]["code"]) != "014mir" {
		t.Fatalf("unresolved singer profiles must be omitted: %#v", got)
	}
}

func TestMetadataIgpRecovery(t *testing.T) {
	metadata := metadataForG2Test(t)
	resolver := func(string) Object { return nil }
	candidateTitle := "未来へ　続く星空の歌"
	rows := map[string][]Object{
		"scrobj_s04mir.unity3d": {
			{"category": "lyrics", "source": "歌おう 未来へ続く星空の歌 ずっと"},
		},
		"igp_014mir_jp.gtx": {
			{"item_key": "ld_song_name_9999", "source": candidateTitle},
		},
	}
	recovered := metadata.RecoverIgpSongTitles(rows, resolver)
	song := recovered["scrobj_s04mir.unity3d"]
	if song == nil {
		t.Fatal("single normalized iGP title should be recovered")
	}
	if Str(song["name_ja"]) != candidateTitle || Str(song["name_zh"]) != "" ||
		song["type"] != nil || Int(song["mst_song_id"]) != 0 ||
		Str(song["canonical_key"]) != "s04mir" || song["variant_of"] != nil {
		t.Fatalf("recovered song contract changed: %#v", song)
	}
	if ids, ok := song["default_singer_ids"].([]any); !ok || len(ids) != 0 {
		t.Fatalf("recovered cast must stay empty: %#v", song["default_singer_ids"])
	}
	source := Obj(song["title_source"])
	if Str(source["kind"]) != "igp_lyric_match" || Str(source["bundle"]) != "igp_014mir_jp.gtx" ||
		Str(source["item_key"]) != "ld_song_name_9999" {
		t.Fatalf("title source changed: %#v", source)
	}

	ambiguous := map[string][]Object{
		"scrobj_s04mir.unity3d": rows["scrobj_s04mir.unity3d"],
		"igp_014mir_jp.gtx": {
			{"item_key": "ld_song_name_1", "source": candidateTitle},
			{"item_key": "ld_song_name_2", "source": "もう一つの曲名です"},
		},
	}
	if got := metadata.RecoverIgpSongTitles(ambiguous, resolver); got["scrobj_s04mir.unity3d"] != nil {
		t.Fatal("ambiguous normalized titles must stay unresolved")
	}

	short := map[string][]Object{
		"scrobj_s04mir.unity3d": rows["scrobj_s04mir.unity3d"],
		"igp_014mir_jp.gtx": {
			{"item_key": "ld_song_name_1", "source": "短い"},
		},
	}
	if got := metadata.RecoverIgpSongTitles(short, resolver); got["scrobj_s04mir.unity3d"] != nil {
		t.Fatal("short title must stay unresolved")
	}

	if got := metadata.RecoverIgpSongTitles(rows, func(string) Object {
		return Object{"name_ja": "known"}
	}); got["scrobj_s04mir.unity3d"] != nil {
		t.Fatal("known catalogue song must not be recovered")
	}
}
