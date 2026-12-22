package builddata

import (
	"encoding/base64"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

const (
	defaultSearchChunkSize = 5000
	searchBloomBytes       = 32768
)

var (
	eventTopicRE       = regexp.MustCompile(`^event_([0-9]+)_story_(intro|[0-9]+|chat)$`)
	mainTopicRE        = regexp.MustCompile(`^main_(intro|befo|after|blst|chat)_([0-9]+)$`)
	specialTopicRE     = regexp.MustCompile(`^special_([0-9]+)_(.+)_([0-9]+)$`)
	birthdayTopicRE    = regexp.MustCompile(`^birth_([a-z0-9]+)_([0-9]{3}[a-z]{3})_([0-9]+)$`)
	textualItemKeyRE   = regexp.MustCompile(`_title$|_synopsis$`)
	theaterAnnivRE     = regexp.MustCompile(`記念公演|纪念公演|劇場(?:の)?記念日|剧场.{0,10}纪念日`)
	anyAnniversaryRE   = regexp.MustCompile(`(?i)(?:周年|anniversary)`)
	entityAnnivRE      = regexp.MustCompile(`[『《]([^』》]+)[』》][^。\n]{0,18}?([0-9]+)[[:space:]]*周年`)
	editionAnnivRE     = regexp.MustCompile(`([0-9]+)[[:space:]]*周年`)
	searchMarkupRE     = regexp.MustCompile(`(?i)</?(?:b|color(?:=[^>]+)?)>`)
	usefulTitleEmptyRE = regexp.MustCompile(`(?i)^(?:无|無|なし|none|n/a|[-ー—])$`)
)

var referenceNames = Object{
	"ST_jp.gtx": "剧情标题与简介",
	"MD_jp.gtx": "界面与游戏资料",
	"CD_jp.gtx": "卡片资料",
	"CM_jp.gtx": "剧场日常对话",
	"MB_jp.gtx": "剧场白板留言",
}

// DecorateLibraryBundles adds the same topic, participant and readable-title
// metadata as scripts/library_data.mjs before catalogue and discovery emission.
func (m *Metadata) DecorateLibraryBundles(bundles []Bundle) {
	people := libraryPeople(m)
	texts := make(map[string]Object)
	participants := make(map[string]map[string]struct{})
	anniversaries := make(map[string]string)

	for _, bundle := range bundles {
		record := bundle.Record
		if record == nil {
			continue
		}
		key := recordKey(record)
		name := libraryStem(record)
		if match := eventTopicRE.FindStringSubmatch(name); match != nil && match[2] == "intro" {
			var opening strings.Builder
			for index, row := range bundle.compactRows() {
				if index > 0 {
					opening.WriteByte('\n')
				}
				opening.WriteString(nonEmptyText(row.get("translation")))
				opening.WriteByte(' ')
				opening.WriteString(Str(row.get("source")))
			}
			text := opening.String()
			theater := theaterAnnivRE.MatchString(text)
			if theater || anyAnniversaryRE.MatchString(text) {
				entity := entityAnnivRE.FindStringSubmatch(text)
				edition := ""
				if found := editionAnnivRE.FindStringSubmatch(text); found != nil {
					edition = found[1]
				}
				eventNumber := match[1]
				var label string
				switch {
				case theater:
					label = fmt.Sprintf("剧场周年纪念 · 活动 %d", decimalNumber(eventNumber))
				case entity != nil:
					label = entity[1] + " · " + entity[2] + " 周年纪念"
				default:
					label = edition
					if label != "" {
						label += " "
					}
					label += fmt.Sprintf("周年纪念 · 活动 %d", decimalNumber(eventNumber))
				}
				anniversaries["event-"+eventNumber] = label
			}
		}

		if participants[key] == nil {
			participants[key] = make(map[string]struct{})
		}
		for _, row := range bundle.compactRows() {
			code := Str(Obj(row.get("idol"))["code"])
			if _, exists := people[code]; exists && code != "" {
				participants[key][code] = struct{}{}
			}
			itemKey := Str(row.get("item_key"))
			if !textualItemKeyRE.MatchString(itemKey) {
				continue
			}
			previous := texts[itemKey]
			if previous == nil || Num(row.get("version")) >= Num(previous["version"]) {
				texts[itemKey] = row.object()
			}
		}
	}

	for _, bundle := range bundles {
		record := bundle.Record
		if record == nil {
			continue
		}
		name := libraryStem(record)
		title := texts[name+"_title"]
		synopsis := texts[name+"_synopsis"]
		if title != nil && (usefulLibraryTitle(title["translation"]) || usefulLibraryTitle(title["source"])) {
			record["title"] = Object{
				"name_ja": usefulLibraryTitleValue(title["source"]),
				"name_zh": usefulLibraryTitleValue(title["translation"]),
			}
		}
		if !Truth(record["title"]) {
			switch Str(record["bundle"]) {
			case "ST_jp.gtx":
				record["title"] = Object{"name_ja": "", "name_zh": referenceNames["ST_jp.gtx"]}
			case "MD_jp.gtx":
				record["title"] = Object{"name_ja": "", "name_zh": referenceNames["MD_jp.gtx"]}
			case "CD_jp.gtx":
				record["title"] = Object{"name_ja": "", "name_zh": referenceNames["CD_jp.gtx"]}
			case "CM_jp.gtx":
				record["title"] = Object{"name_ja": "", "name_zh": referenceNames["CM_jp.gtx"]}
			case "MB_jp.gtx":
				record["title"] = Object{"name_ja": "", "name_zh": referenceNames["MB_jp.gtx"]}
			}
		}
		if synopsis != nil {
			text := nonEmptyText(synopsis["translation"])
			if text == "" {
				text = Str(synopsis["source"])
			}
			record["summary"] = truncateUTF16(text, 300)
		}
		codes := make([]string, 0, len(participants[recordKey(record)]))
		for code := range participants[recordKey(record)] {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		record["participants"] = codes

		topic := topicForLibraryRecord(record, people)
		if topic == nil {
			record["topic"] = nil
		} else {
			record["topic"] = topic
		}
		if topic != nil {
			id := Str(topic["id"])
			if label, exists := anniversaries[id]; exists {
				topic["kind"] = "anniversary"
				topic["label"] = label
			}
			record["reading_category"] = record["category"]
			if Str(topic["kind"]) == "main" {
				record["reading_category"] = "main_commu"
			}
			topic["file"] = "library/topics/" + id + ".json"
		} else {
			record["reading_category"] = record["category"]
		}
		if !Truth(record["title"]) && topic != nil {
			record["title"] = Object{
				"name_ja": "",
				"name_zh": Str(topic["label"]) + " · " + Str(topic["chapter_label"]),
			}
		}
	}
}

func libraryPeople(m *Metadata) map[string]Object {
	people := make(map[string]Object)
	if m == nil {
		return people
	}
	for _, idol := range m.Idols {
		code := Str(idol["code"])
		if code != "" {
			people[code] = Obj(Clone(idol))
		}
	}
	for code, raw := range m.Speakers {
		if len(code) < 3 || !strings.HasPrefix(code, "20") || !isASCIIDigit(code[2]) {
			continue
		}
		speaker := Obj(raw)
		people[code] = Object{
			"name_ja": Str(speaker["name_ja"]),
			"name_zh": Str(speaker["name_zh"]),
			"code":    code,
			"id":      decimalNumber(code[:3]),
			"type":    "Guest",
			"color":   "#0f766e",
		}
	}
	return people
}

func libraryStem(record Object) string {
	name := metadataStripSuffix(Str(record["bundle"]), ".unity3d")
	return metadataStripSuffix(name, "_jp.gtx")
}

func recordKey(record Object) string {
	return Str(record["channel"]) + ":" + Str(record["category"]) + ":" + Str(record["bundle"])
}

func usefulLibraryTitle(value any) bool {
	text := trimJSWhitespace(Str(value))
	return text != "" && !usefulTitleEmptyRE.MatchString(text)
}

func usefulLibraryTitleValue(value any) string {
	if usefulLibraryTitle(value) {
		return Str(value)
	}
	return ""
}

func nonEmptyText(value any) string {
	text := Str(value)
	if text != "" {
		return text
	}
	return ""
}

func topicForLibraryRecord(record Object, people map[string]Object) Object {
	name := libraryStem(record)
	if match := eventTopicRE.FindStringSubmatch(name); match != nil {
		order := any(nil)
		chapterLabel := ""
		switch match[2] {
		case "intro":
			order = 0
			chapterLabel = "序章"
		case "chat":
			chapterLabel = "活动短信与聊天"
		default:
			number := decimalNumber(match[2])
			order = number
			chapterLabel = fmt.Sprintf("第 %d 章", number)
		}
		return Object{
			"id":            "event-" + match[1],
			"kind":          "event",
			"label":         fmt.Sprintf("活动 %d", decimalNumber(match[1])),
			"order":         order,
			"chapter_label": chapterLabel,
		}
	}
	if match := mainTopicRE.FindStringSubmatch(name); match != nil {
		orders := map[string]int{"intro": 0, "befo": 1, "after": 2}
		labels := map[string]string{"intro": "开场", "befo": "演出前", "after": "演出后", "blst": "博客", "chat": "短信"}
		order := any(nil)
		if number, exists := orders[match[1]]; exists {
			order = number
		}
		return Object{
			"id":            "main-" + match[2],
			"kind":          "main",
			"label":         fmt.Sprintf("主线第 %d 话", decimalNumber(match[2])),
			"order":         order,
			"chapter_label": labels[match[1]],
		}
	}
	if match := specialTopicRE.FindStringSubmatch(name); match != nil {
		title := Obj(record["title"])
		label := nonEmptyText(title["name_zh"])
		if label == "" {
			label = nonEmptyText(title["name_ja"])
		}
		kind := "special"
		if anyAnniversaryRE.MatchString(label + " " + Str(record["summary"])) {
			kind = "anniversary"
		}
		if label == "" {
			label = fmt.Sprintf("特别企划 %d", decimalNumber(match[1]))
		}
		return Object{
			"id":            "special-" + match[1] + "-" + match[2],
			"kind":          kind,
			"label":         label,
			"order":         decimalNumber(match[3]),
			"chapter_label": fmt.Sprintf("第 %d 章", decimalNumber(match[3])),
		}
	}
	if match := birthdayTopicRE.FindStringSubmatch(name); match != nil {
		person := people[match[2]]
		if person != nil {
			label := nonEmptyText(person["name_zh"])
			if label == "" {
				label = nonEmptyText(person["name_ja"])
			}
			number := decimalNumber(match[3])
			return Object{
				"id":            "birthday-" + match[2],
				"kind":          "birthday",
				"label":         label + " · 生日纪念",
				"order":         nil,
				"chapter_label": fmt.Sprintf("纪念篇 %d", number),
				"edition":       number,
			}
		}
	}
	return nil
}

func decimalNumber(text string) int {
	number, err := strconv.Atoi(text)
	if err != nil {
		return 0
	}
	return number
}

func truncateUTF16(value string, limit int) string {
	units := utf16.Encode([]rune(value))
	if len(units) <= limit {
		return value
	}
	return string(utf16.Decode(units[:limit]))
}

// EmitLibrary writes topic, idol and library-index documents in source order.
func (m *Metadata) EmitLibrary(files map[string][]byte, entries []Object) error {
	if files == nil {
		return fmt.Errorf("library output map is nil")
	}
	return m.emitLibrary(collectingSink(files), entries)
}

func (m *Metadata) emitLibrary(sink DocumentSink, entries []Object) error {
	type topicState struct {
		topic    Object
		chapters []Object
	}
	topics := make([]*topicState, 0)
	topicsByID := make(map[string]*topicState)
	for _, entry := range entries {
		rawTopic, exists := entry["topic"]
		if !exists || rawTopic == nil {
			continue
		}
		topic := Obj(Clone(rawTopic))
		id := Str(topic["id"])
		state := topicsByID[id]
		if state == nil {
			state = &topicState{topic: topic}
			topicsByID[id] = state
			topics = append(topics, state)
		}
		state.chapters = append(state.chapters, compactLibraryEntry(entry))
	}

	numeric := collate.New(language.English, collate.Numeric)
	topicIndex := make([]Object, 0, len(topics))
	for _, state := range topics {
		topic := state.topic
		chapters := state.chapters
		sort.SliceStable(chapters, func(i, j int) bool {
			a, b := Obj(chapters[i]["topic"]), Obj(chapters[j]["topic"])
			aOrder, aHas := a["order"], a["order"] != nil
			bOrder, bHas := b["order"], b["order"] != nil
			if aHas && bHas {
				if compare := int(Int(aOrder)) - int(Int(bOrder)); compare != 0 {
					return compare < 0
				}
			} else if aHas != bHas {
				return aHas
			}
			aEdition, bEdition := Int(a["edition"]), Int(b["edition"])
			if aEdition != bEdition {
				return aEdition < bEdition
			}
			return numeric.CompareString(Str(chapters[i]["bundle"]), Str(chapters[j]["bundle"])) < 0
		})
		numbered := make([]Object, 0, len(chapters))
		related := make([]Object, 0, len(chapters))
		orders := make(map[int]struct{})
		for _, chapter := range chapters {
			chapterTopic := Obj(chapter["topic"])
			if chapterTopic["order"] == nil {
				related = append(related, chapter)
				continue
			}
			numbered = append(numbered, chapter)
			orders[Int(chapterTopic["order"])] = struct{}{}
		}
		topic["continuous"] = len(numbered) > 1 && len(orders) == len(numbered)
		topic["related"] = related
		if len(numbered) > 0 {
			topic["chapters"] = numbered
		} else {
			topic["chapters"] = related
			topic["related"] = []Object{}
		}
		file := Str(topic["file"])
		if err := putDocument(sink, file, topic); err != nil {
			return err
		}
		chaptersForCount := Rows(topic["chapters"])
		excerpt := ""
		for _, chapter := range chaptersForCount {
			if summary := nonEmptyText(chapter["summary"]); summary != "" {
				excerpt = summary
				break
			}
		}
		topicIndex = append(topicIndex, Object{
			"id":         Str(topic["id"]),
			"file":       file,
			"kind":       Str(topic["kind"]),
			"label":      Str(topic["label"]),
			"count":      len(chaptersForCount) + len(Rows(topic["related"])),
			"continuous": Truth(topic["continuous"]),
			"excerpt":    excerpt,
		})
	}

	songs := groupLibrarySongs(entries)
	songsByIdol := make(map[string][]Object)
	for _, song := range songs {
		compactSong := compactLibraryEntry(song)
		versions := make([]Object, 0, len(Rows(song["versions"])))
		for _, version := range Rows(song["versions"]) {
			versions = append(versions, compactLibraryEntry(version))
		}
		compactSong["versions"] = versions
		seen := make(map[string]struct{})
		for _, member := range Rows(Obj(song["song"])["default_singers"]) {
			code := Str(member["code"])
			if code == "" {
				continue
			}
			if _, exists := seen[code]; exists {
				continue
			}
			seen[code] = struct{}{}
			songsByIdol[code] = append(songsByIdol[code], compactSong)
		}
	}

	nonLyricByIdol := make(map[string][]Object)
	for _, entry := range entries {
		if Str(entry["category"]) == "lyrics" {
			continue
		}
		seen := make(map[string]struct{})
		for _, rawCode := range Arr(entry["participants"]) {
			code := Str(rawCode)
			if code == "" {
				continue
			}
			if _, exists := seen[code]; exists {
				continue
			}
			seen[code] = struct{}{}
			nonLyricByIdol[code] = append(nonLyricByIdol[code], entry)
		}
	}

	people := libraryPeople(m)
	idols := make([]Object, 0, len(people))
	for _, idol := range people {
		idols = append(idols, idol)
	}
	sort.SliceStable(idols, func(i, j int) bool { return Int(idols[i]["id"]) < Int(idols[j]["id"]) })
	idolIndex := make([]Object, 0, len(idols))
	for _, idol := range idols {
		code := Str(idol["code"])
		relatedSongs := songsByIdol[code]
		if relatedSongs == nil {
			relatedSongs = make([]Object, 0)
		}
		related := nonLyricByIdol[code]
		if related == nil {
			related = make([]Object, 0)
		}
		birthday := make([]Object, 0)
		stories := make([]Object, 0)
		other := make([]Object, 0)
		for _, entry := range related {
			if Str(entry["domain"]) == "birth" {
				birthday = append(birthday, compactLibraryEntry(entry))
			}
		}
		for _, entry := range related {
			if isStoryLibraryEntry(entry) {
				stories = append(stories, entry)
			}
		}
		sort.SliceStable(stories, func(i, j int) bool {
			aTopic, bTopic := Obj(stories[i]["topic"]), Obj(stories[j]["topic"])
			aMain, bMain := Str(aTopic["kind"]) == "main", Str(bTopic["kind"]) == "main"
			if aMain != bMain {
				return aMain
			}
			if compare := numeric.CompareString(Str(aTopic["id"]), Str(bTopic["id"])); compare != 0 {
				return compare < 0
			}
			aOrder, bOrder := orderForSort(aTopic["order"]), orderForSort(bTopic["order"])
			return aOrder < bOrder
		})
		storyObjects := make([]Object, 0, len(stories))
		for _, entry := range stories {
			storyObjects = append(storyObjects, compactLibraryEntry(entry))
		}
		for _, entry := range related {
			if !isStoryLibraryEntry(entry) && Str(entry["domain"]) != "birth" {
				other = append(other, compactLibraryEntry(entry))
			}
		}
		file := "library/idols/" + code + ".json"
		if err := putDocument(sink, file, Object{
			"idol":     idol,
			"songs":    relatedSongs,
			"stories":  storyObjects,
			"birthday": birthday,
			"other":    other,
		}); err != nil {
			return err
		}
		idolIndex = append(idolIndex, Object{
			"id":      idol["id"],
			"code":    code,
			"name_ja": idol["name_ja"],
			"name_zh": idol["name_zh"],
			"type":    idol["type"],
			"color":   idol["color"],
			"file":    file,
			"counts": Object{
				"songs":    len(relatedSongs),
				"stories":  len(storyObjects),
				"birthday": len(birthday),
				"other":    len(other),
			},
		})
	}
	sort.SliceStable(topicIndex, func(i, j int) bool {
		return numeric.CompareString(Str(topicIndex[i]["id"]), Str(topicIndex[j]["id"])) < 0
	})
	return putDocument(sink, "library/index.json", Object{
		"schema_version": 1,
		"idols":          idolIndex,
		"topics":         topicIndex,
	})
}

func compactLibraryEntry(entry Object) Object {
	result := Object{}
	for _, key := range []string{
		"bundle", "file", "category", "reading_category", "channel", "title",
		"summary", "song", "topic", "participants", "total", "translated",
		"pending", "untranslated", "not_needed",
	} {
		if value, exists := entry[key]; exists {
			result[key] = Clone(value)
		}
	}
	result["label"] = readableLibraryLabel(entry)
	return result
}

func readableLibraryLabel(entry Object) string {
	song := Obj(entry["song"])
	if Str(entry["category"]) == "lyrics" {
		nameJA := Str(song["name_ja"])
		if nameJA == "" {
			base := nonEmptyText(entry["base"])
			if base == "" {
				base = nonEmptyText(entry["bundle"])
			}
			if base == "" {
				base = "未知资源"
			}
			return "曲名待确认（" + base + "）"
		}
	}
	title := Obj(entry["title"])
	for _, value := range []any{
		title["name_zh"], title["name_ja"], entry["label"], song["name_zh"],
		song["name_ja"], entry["base"],
	} {
		if text := nonEmptyText(value); text != "" {
			return text
		}
	}
	return "未命名内容"
}

func groupLibrarySongs(entries []Object) []Object {
	groups := make([]Object, 0)
	byKey := make(map[string]Object)
	for _, entry := range entries {
		if Str(entry["category"]) != "lyrics" {
			continue
		}
		key := librarySongKey(entry)
		group := byKey[key]
		if group == nil {
			group = Object{
				"versions":  []Object{},
				"group_key": key,
			}
			byKey[key] = group
			groups = append(groups, group)
		}
		group["versions"] = append(Rows(group["versions"]), entry)
	}

	plain := collate.New(language.English)
	for _, group := range groups {
		versions := Rows(group["versions"])
		sort.SliceStable(versions, func(i, j int) bool {
			aVariant := Truth(Obj(versions[i]["song"])["variant_of"])
			bVariant := Truth(Obj(versions[j]["song"])["variant_of"])
			if aVariant != bVariant {
				return !aVariant
			}
			return plain.CompareString(Str(versions[i]["bundle"]), Str(versions[j]["bundle"])) < 0
		})
		primary := versions[0]
		for key, value := range primary {
			group[key] = Clone(value)
		}
		group["versions"] = versions
		group["group_key"] = librarySongKey(primary)
		singers := make([]Object, 0)
		singerIndexes := make(map[string]int)
		for _, version := range versions {
			for _, singer := range Rows(Obj(version["song"])["default_singers"]) {
				code := Str(singer["code"])
				if index, exists := singerIndexes[code]; exists {
					singers[index] = singer
					continue
				}
				singerIndexes[code] = len(singers)
				singers = append(singers, singer)
			}
		}
		if song, exists := primary["song"]; exists && song != nil {
			songCopy := Obj(Clone(song))
			songCopy["default_singers"] = singers
			group["song"] = songCopy
		} else {
			delete(group, "song")
		}
		for _, field := range []string{"total", "translated", "untranslated", "pending", "not_needed"} {
			sum := 0.0
			for _, version := range versions {
				sum += Num(version[field])
			}
			group[field] = sum
		}
	}
	return groups
}

func librarySongKey(entry Object) string {
	channel := nonEmptyText(entry["channel"])
	if channel == "" {
		channel = "assets"
	}
	song := Obj(entry["song"])
	if id := Num(song["mst_song_id"]); id > 0 {
		return channel + ":song:" + strconv.FormatFloat(id, 'f', -1, 64)
	}
	canonical := nonEmptyText(song["canonical_key"])
	if canonical == "" {
		canonical = nonEmptyText(song["variant_of"])
	}
	if canonical != "" {
		return channel + ":song:" + canonical
	}
	identity := nonEmptyText(entry["file"])
	if identity == "" {
		identity = nonEmptyText(entry["bundle"])
	}
	if identity == "" {
		identity = nonEmptyText(entry["base"])
	}
	return channel + ":file:" + identity
}

func isStoryLibraryEntry(entry Object) bool {
	if entry["topic"] == nil {
		return false
	}
	switch Str(Obj(entry["topic"])["kind"]) {
	case "main", "event", "anniversary", "special":
		return true
	default:
		return false
	}
}

func orderForSort(value any) float64 {
	if value == nil {
		return math.Inf(1)
	}
	return Num(value)
}

// EmitSearch writes category-grouped, bounded search shards and their Bloom proof.
func (m *Metadata) EmitSearch(files map[string][]byte, bundles []Bundle, entries []Object, chunkSize int) error {
	if files == nil {
		return fmt.Errorf("search output map is nil")
	}
	return m.emitSearch(collectingSink(files), bundles, entries, chunkSize)
}

func (m *Metadata) emitSearch(sink DocumentSink, bundles []Bundle, entries []Object, chunkSize int) error {
	if chunkSize <= 0 {
		chunkSize = defaultSearchChunkSize
	}
	byBundle := make(map[string]Object, len(entries))
	for _, entry := range entries {
		byBundle[recordKey(entry)] = entry
	}
	ordered := append([]Bundle(nil), bundles...)
	numeric := collate.New(language.English, collate.Numeric)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i].Record, ordered[j].Record
		if compare := numeric.CompareString(Str(a["reading_category"]), Str(b["reading_category"])); compare != 0 {
			return compare < 0
		}
		return numeric.CompareString(Str(a["file"]), Str(b["file"])) < 0
	})

	shards := make([]Object, 0)
	rows := make([]any, 0, chunkSize)
	definitions := make([]any, 0)
	definitionIndexes := make(map[string]int)
	category := ""
	part := 0
	flush := func() error {
		if len(rows) == 0 {
			return nil
		}
		part++
		file := fmt.Sprintf("search/part-%04d.json", part)
		texts := make([]string, 0, len(rows)*2)
		for _, raw := range rows {
			row := Arr(raw)
			texts = append(texts, Str(row[3]), Str(row[4]))
		}
		bloom := base64.StdEncoding.EncodeToString(buildSearchBloom(texts))
		if err := putDocument(sink, file, Object{"files": definitions, "rows": rows}); err != nil {
			return err
		}
		shards = append(shards, Object{
			"file":     file,
			"category": category,
			"count":    len(rows),
			"bloom":    bloom,
		})
		rows = make([]any, 0, chunkSize)
		definitions = make([]any, 0)
		definitionIndexes = make(map[string]int)
		return nil
	}

	for _, bundle := range ordered {
		record, pageRows := bundle.Record, bundle.compactRows()
		nextCategory := Str(record["reading_category"])
		if nextCategory != category {
			if err := flush(); err != nil {
				return err
			}
			category = nextCategory
		}
		entry := byBundle[recordKey(record)]
		if len(pageRows) > 0 && entry == nil {
			return fmt.Errorf("search entry is missing for %s", recordKey(record))
		}
		for index, row := range pageRows {
			if len(rows) >= chunkSize {
				if err := flush(); err != nil {
					return err
				}
			}
			file := Str(record["file"])
			definitionIndex, exists := definitionIndexes[file]
			if !exists {
				definitionIndex = len(definitions)
				definitionIndexes[file] = definitionIndex
				people := make([]any, 0)
				if song, hasSong := entry["song"]; hasSong && song != nil {
					for _, singer := range Rows(Obj(song)["default_singers"]) {
						people = append(people, Str(singer["code"]))
					}
				} else {
					people = append(people, Arr(entry["participants"])...)
				}
				page := Int(record["page"])
				if page == 0 {
					page = 1
				}
				definitions = append(definitions, []any{
					Str(entry["file"]), category, readableLibraryLabel(entry), page, people,
				})
			}
			translation := nonEmptyText(row.get("translation"))
			rows = append(rows, []any{
				definitionIndex,
				Int(record["first_index"]) + index,
				Str(row.get("item_key")),
				Str(row.get("source")),
				translation,
				Str(row.get("status")),
				Str(Obj(row.get("idol"))["code"]),
			})
		}
	}
	if err := flush(); err != nil {
		return err
	}
	total := 0
	for _, shard := range shards {
		total += Int(shard["count"])
	}
	return putDocument(sink, "search/index.json", Object{
		"schema_version": 1,
		"total":          total,
		"shards":         shards,
	})
}

func normalizeSearchText(value string) string {
	stripped := searchMarkupRE.ReplaceAllString(value, "")
	normalized := strings.ToLower(norm.NFKC.String(stripped))
	var output strings.Builder
	pendingSpace := false
	for _, char := range normalized {
		if isJSWhitespace(char) {
			pendingSpace = output.Len() > 0
			continue
		}
		if pendingSpace {
			output.WriteByte(' ')
			pendingSpace = false
		}
		output.WriteRune(char)
	}
	return output.String()
}

func searchTokens(value string) []string {
	chars := []rune(normalizeSearchText(value))
	capacity := len(chars) * 2
	if capacity > 0 {
		capacity--
	}
	tokens := make([]string, 0, capacity)
	for _, char := range chars {
		tokens = append(tokens, "c:"+string(char))
	}
	for index := 1; index < len(chars); index++ {
		tokens = append(tokens, "b:"+string(chars[index-1])+string(chars[index]))
	}
	return tokens
}

func searchHashes(token string) (uint32, uint32) {
	a, b := uint32(2166136261), uint32(5381)
	for _, code := range utf16.Encode([]rune(token)) {
		a = (a ^ uint32(code)) * uint32(16777619)
		b = (b * 33) ^ uint32(code)
	}
	return a, b
}

func buildSearchBloom(texts []string) []byte {
	bits := make([]byte, searchBloomBytes)
	for _, text := range texts {
		seen := make(map[string]struct{})
		for _, token := range searchTokens(text) {
			if _, exists := seen[token]; exists {
				continue
			}
			seen[token] = struct{}{}
			first, second := searchHashes(token)
			for _, hash := range []uint32{first, second} {
				bit := hash % uint32(searchBloomBytes*8)
				bits[bit>>3] |= 1 << (bit & 7)
			}
		}
	}
	return bits
}
