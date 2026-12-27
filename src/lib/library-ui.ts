import { bundleLabel, loadBundle, loadCategoryIndex, loadLibrary, loadLibraryFile, progressPercent, dataUrl } from "./data.ts";
import { CATEGORY_RULES } from "./taxonomy.ts";
import { groupSongs, primaryVersion, singerSummary, songKey, versionLabel } from "./songs.ts";
import { alignLyrics, chapterContext, readableLabel } from "./library.ts";
import { browserPersonalStore, itemId } from "./personal.ts";
import { normalizeSearch, searchCorpus } from "./search-core.ts";
import { contrastInk, svgIcon } from "./ui.ts";
import type { SearchResult } from "./search-core.ts";
import type {
  LibraryCardEntry,
  LibraryIdol,
  LibraryIdolFile,
  LibraryIndexView,
  LibraryTopicFile,
  LibraryTopicSummary,
  LibraryUiDependencies,
  LibraryUiState,
  FavoriteEntry,
  ReadBundleView,
  RouteParams,
} from "../ui-types.ts";
import type { BundleLine, Idol } from "../types.ts";
import { isRecord } from "../types.ts";
import type { LyricLine } from "./library.ts";
import type { Bookmark } from "./personal.ts";
import type { SearchWorkerResponse } from "./search-worker.ts";
import type {
  ElementChildren,
  ElementProps,
  IconName,
  $ as dollar,
  clear as clearElement,
  el as createElement,
} from "./ui.ts";
import type { SongEntry } from "./songs.ts";
import type { LibraryFile, LibraryIndex } from "./data.ts";

const TOPIC_KINDS: Readonly<Record<string, string>> = {
  event: "活动",
  main: "主线",
  anniversary: "周年",
  special: "特别企划",
  birthday: "生日",
};

export interface LibraryUiController {
  favoriteButton(entry: FavoriteEntry): HTMLButtonElement;
  profileLink(idol: Idol): HTMLButtonElement;
  bindEvents(): () => void;
  beforeRoute(view: string): void;
  afterRoute(params: RouteParams): Promise<void>;
  afterRead(
    bundle: ReadBundleView,
    entry: LibraryCardEntry | null,
    params: RouteParams,
  ): Promise<void>;
  render(view: string, params: RouteParams): Promise<void> | void;
}

export interface LibraryUiDependenciesView extends LibraryUiDependencies {
  $: typeof dollar;
  el: typeof createElement;
  clear: typeof clearElement;
}

interface CurrentReading {
  entry: LibraryCardEntry;
  id: string;
  p: number;
}

type BookmarkView = Bookmark;

function idolGroupClass(type: string | null | undefined): string {
  if (type === "Princess") return "g1";
  if (type === "Fairy") return "g2";
  if (type === "Angel") return "g3";
  return "";
}

function categoryName(value: string): string {
  if (Object.hasOwn(CATEGORY_RULES, value)) {
    const id = value as keyof typeof CATEGORY_RULES;
    return CATEGORY_RULES[id]?.name || "阅读内容";
  }
  return "阅读内容";
}

function isLibraryCardEntry(value: unknown): value is LibraryCardEntry {
  return isRecord(value) &&
    typeof value.file === "string" &&
    typeof value.category === "string" &&
    (value.label === undefined || typeof value.label === "string");
}

function isIdol(value: unknown): value is Idol {
  return isRecord(value) &&
    typeof value.id === "number" &&
    typeof value.code === "string" &&
    typeof value.name_ja === "string" &&
    typeof value.name_zh === "string" &&
    typeof value.type === "string" &&
    typeof value.color === "string";
}

function isLibraryIdol(value: unknown): value is LibraryIdol {
  if (!isRecord(value) || !isRecord(value.counts)) return false;
  return typeof value.id === "number" &&
    typeof value.code === "string" &&
    typeof value.name_ja === "string" &&
    typeof value.name_zh === "string" &&
    typeof value.type === "string" &&
    typeof value.color === "string" &&
    typeof value.file === "string" &&
    typeof value.counts.songs === "number" &&
    typeof value.counts.stories === "number" &&
    typeof value.counts.birthday === "number" &&
    typeof value.counts.other === "number";
}

function isTopicSummary(value: unknown): value is LibraryTopicSummary {
  return isRecord(value) &&
    typeof value.id === "string" &&
    typeof value.file === "string" &&
    typeof value.kind === "string" &&
    typeof value.label === "string" &&
    typeof value.count === "number" &&
    typeof value.continuous === "boolean" &&
    typeof value.excerpt === "string";
}

function cardEntries(value: unknown): LibraryCardEntry[] {
  return Array.isArray(value) ? value.filter(isLibraryCardEntry) : [];
}

function savedCard(entry: Bookmark): LibraryCardEntry {
  return {
    ...entry,
    bundle: entry.id,
  };
}

function isCardLike(entry: SongEntry): entry is LibraryCardEntry {
  return typeof entry.file === "string" &&
    typeof entry.category === "string";
}

function libraryIndexView(index: LibraryIndex): LibraryIndexView {
  const idols: LibraryIdol[] = [];
  for (const value of index.idols || []) {
    if (isLibraryIdol(value)) idols.push(value);
  }
  const topics: LibraryTopicSummary[] = [];
  for (const value of index.topics || []) {
    if (isTopicSummary(value)) topics.push(value);
  }
  return {
    ...index,
    idols,
    topics,
  };
}

function idolFile(document: LibraryFile): LibraryIdolFile {
  if (!isIdol(document.idol)) {
    throw new Error("Library idol document is missing its idol record.");
  }
  return {
    idol: document.idol,
    songs: cardEntries(document.songs),
    stories: cardEntries(document.stories),
    birthday: cardEntries(document.birthday),
    other: cardEntries(document.other),
  };
}

function topicFile(document: LibraryFile): LibraryTopicFile {
  return {
    id: String(document.id || ""),
    ...(typeof document.file === "string" ? { file: document.file } : {}),
    kind: String(document.kind || ""),
    label: String(document.label || ""),
    continuous: document.continuous === true,
    chapters: cardEntries(document.chapters),
    related: cardEntries(document.related),
  };
}

interface CompareData {
  left: LibraryCardEntry;
  right: LibraryCardEntry;
  a: CompareLine[];
  b: CompareLine[];
}

interface CompareLine extends BundleLine {
  [key: string]: unknown;
}

interface SearchWorkerState {
  worker: Worker | null;
  controller: AbortController | null;
}

export function createLibraryUi(
  { $, el, clear, navigate, renderPager, toast, renderSongCard, state }:
    LibraryUiDependenciesView,
): LibraryUiController {
  const personal = browserPersonalStore();
  let renderId = 0;
  let currentReading: CurrentReading | null = null;
  let lastVisit = "";
  let positionTimer: ReturnType<typeof setTimeout> | undefined;
  const workerState: SearchWorkerState = { worker: null, controller: null };
  let searchId = 0;
  let suppressPosition = true;
  let readingTouched = false;
  let searchResults: SearchResult[] = [];
  let searchPage = 1;
  let searchQuery = "";
  let searchSummary = "";
  let compareData: CompareData | null = null;
  const button = (
    text: string,
    onclick: (event: MouseEvent) => void,
    extra: ElementProps = {},
  ): HTMLButtonElement =>
    el("button", {
      type: "button",
      class: "btn",
      text,
      onclick,
      ...extra,
    });
  const bookmark = (entry: FavoriteEntry): BookmarkView => ({
    id: entry.id || itemId(entry),
    file: entry.file || "",
    label: entry.label || bundleLabel(entry),
    category: entry.category || "",
    updated_at: 0,
  });
  const profileLink = (idol: Idol): HTMLButtonElement =>
    button(idol.name_zh || idol.name_ja, () => navigate("idol", {
      id: idol.code,
    }), { class: "idol-link" });
  function setFavoriteVisual(target: HTMLButtonElement, active: boolean): void {
    clear(target);
    target.append(svgIcon("star", { filled: active, size: 14 }), el("span", { text: active ? "已收藏" : "收藏" }));
    target.classList.toggle("is-favorited", active);
    target.setAttribute("aria-pressed", String(active));
  }
  function favoriteButton(entry: FavoriteEntry): HTMLButtonElement {
    const item = bookmark(entry);
    const target = el("button", {
      type: "button",
      class: "btn btn-ghost favorite-button",
      onclick: () => {
        const persisted = personal.toggleFavorite(item);
        setFavoriteVisual(target, personal.isFavorite(item.id));
        if (!persisted) toast("此浏览器暂时无法保存记录，收藏仅在本次打开期间保留。", "err");
      },
    });
    setFavoriteVisual(target, personal.isFavorite(item.id));
    return target;
  }
  function openSaved(item: { id?: string; file?: string }): void {
    if (!item.id || !item.file) return;
    const position = personal.position(item.id);
    navigate("read", { file: item.file, ...(position ? { p: position.p, l: position.line } : {}) });
  }
  function entryCard(
    entry: LibraryCardEntry,
    { idol = "", saved = false }: { idol?: string; saved?: boolean } = {},
  ): HTMLElement {
    if (entry.song && !saved) return renderSongCard(entry, idol, true);
    const card = el("article", { class: "library-card" }, [
      button(entry.label || readableLabel(entry), () => saved ? openSaved(entry) : navigate("read", { file: entry.file }), { class: "library-open" }),
      el("p", {
        class: "hint",
        text: categoryName(entry.reading_category || entry.category),
      }),
      entry.topic ? el("p", { class: "hint", text: `${entry.topic.label} · ${entry.topic.chapter_label}` }) : null,
      entry.summary ? el("p", { class: "library-excerpt", text: entry.summary }) : null,
      !saved ? el("p", { class: "hint tabular", text: `${progressPercent(entry)}% · ${entry.total || 0} 句` }) : null,
    ]);
    const actions = el("div", { class: "library-actions" }, favoriteButton(entry));
    if (saved && personal.position(entry.id || itemId(entry))) {
      actions.append(button("继续阅读", () => openSaved(entry)));
    }
    card.append(actions);
    return card;
  }
  function pagedList<Entry>(
    host: HTMLElement,
    entries: readonly Entry[],
    makeCard: (entry: Entry) => HTMLElement = entryCard as (
      entry: Entry,
    ) => HTMLElement,
  ): void {
    let page = 1;
    const list = el("div", { class: "library-grid" }), pager = el("div", { class: "pager" });
    host.append(list, pager);
    function draw() {
      clear(list);
      if (!entries.length) list.append(el("p", { class: "empty", text: "暂无对应内容。" }));
      for (const entry of entries.slice((page - 1) * 18, page * 18)) list.append(makeCard(entry));
      renderPager(pager, page, Math.max(1, Math.ceil(entries.length / 18)), (next) => { page = next; draw(); host.scrollIntoView({ block: "start" }); });
    }
    draw();
  }
  async function renderIdols(params: RouteParams): Promise<void> {
    const request = ++renderId;
    const index = libraryIndexView(await loadLibrary());
    if (request !== renderId || state.view !== "idols") return;
    const query = String(params.q || "").trim().toLowerCase();
    $("idols-query").value = query;
    const entries = (index.idols || []).filter((idol) =>
      `${idol.name_zh} ${idol.name_ja}`.toLowerCase().includes(query)
    );
    $("idols-count").textContent = `${entries.length} 位偶像`;
    const host = clear($("idols-list"));
    for (const idol of entries) {
      const groupClass = idolGroupClass(idol.type);
      host.append(el("button", { type: "button", class: "idol-card", onclick: () => navigate("idol", { id: idol.code }) }, [
        el("div", { class: "idol-card-head" }, [
          el("span", { class: "idol-avatar", style: `background:${idol.color};color:${contrastInk(idol.color)}`, text: (idol.name_zh || idol.name_ja).slice(0, 1) }),
          groupClass ? el("span", { class: `idol-group ${groupClass} idol-emblem-wrap`, "aria-hidden": "true" },
            el("span", { class: "idol-group__logo" })) : null,
        ]),
        el("strong", { text: idol.name_zh || idol.name_ja }),
        el("span", { class: "hint tabular", text: `${idol.counts.songs} 首歌曲 · ${idol.counts.stories} 篇剧情 · ${idol.counts.birthday} 篇生日内容` }),
      ]));
    }
    if (!entries.length) host.append(el("p", { class: "empty", text: "没有匹配的偶像。" }));
  }
  async function renderIdol(params: RouteParams): Promise<void> {
    const request = ++renderId;
    const index = libraryIndexView(await loadLibrary());
    const idol = (index.idols || []).find((entry) => entry.code === params.id);
    const host = clear($("idol-content"));
    if (!idol) { $("idol-name").textContent = "未找到偶像"; $("idol-description").textContent = ""; clear($("idol-tabs")); host.append(el("p", { class: "empty", text: "未找到这位偶像。" })); return; }
    const doc = idolFile(await loadLibraryFile(idol.file));
    if (request !== renderId || state.view !== "idol") return;
    $("idol-name").textContent = idol.name_zh || idol.name_ja;
    const descHost = clear($("idol-description"));
    const groupClass = idolGroupClass(idol.type);
    if (groupClass) {
      descHost.append(
        el("span", { class: `idol-group ${groupClass} idol-emblem-wrap idol-emblem-wrap--sm`, "aria-hidden": "true" },
          el("span", { class: "idol-group__logo" })),
        " ",
      );
    }
    descHost.append(document.createTextNode(`${idol.name_ja} · ${idol.counts.songs} 首参与演唱的歌曲`));
    const tabs = clear($("idol-tabs"));
    const sections: Record<
      string,
      readonly [string, LibraryCardEntry[]]
    > = {
      songs: ["参与歌曲", doc.songs],
      stories: ["个人主线与参与剧情", doc.stories],
      birthday: ["生日纪念", doc.birthday],
      other: ["其他相关内容", doc.other],
    };
    const tab = params.tab && sections[params.tab] ? params.tab : "songs";
    for (const [id, [label, entries]] of Object.entries(sections)) tabs.append(button(`${label}（${entries.length}）`,
      () => navigate("idol", { id: idol.code, tab: id }), { class: `domain-tab${tab === id ? " active" : ""}` }));
    host.append(el("p", { class: "hint", text: tab === "songs" ? "按默认演唱成员汇集；点击歌曲会优先打开这位偶像参与的版本。" : "汇集能够确认与这位偶像相关的篇章，阅读时保留完整上下文。" }));
    pagedList(host, sections[tab]?.[1] || [], (entry: LibraryCardEntry) =>
      entryCard(entry, { idol: idol.code })
    );
  }
  async function renderTopics(params: RouteParams): Promise<void> {
    const request = ++renderId;
    const index = libraryIndexView(await loadLibrary());
    if (request !== renderId || state.view !== "topics") return;
    $("topics-query").value = params.q || ""; $("topics-kind").value = params.kind || "";
    const needle = normalizeSearch(params.q);
    const entries = (index.topics || []).filter((topic) => (!params.kind || topic.kind === params.kind)
      && (!needle || normalizeSearch(`${topic.label} ${topic.excerpt}`).includes(needle)));
    $("topics-count").textContent = `${entries.length} 个专题`;
    const host = clear($("topics-list"));
    pagedList(host, entries, (topic) => el("article", { class: "library-card" }, [
      button(topic.label, () => navigate("topic", { id: topic.id }), { class: "library-open" }),
      el("p", { class: "hint tabular", text: `${TOPIC_KINDS[topic.kind] || "专题"} · ${topic.count} 篇${topic.continuous ? " · 支持连续阅读" : ""}` }),
      el("p", { class: "library-excerpt", text: topic.excerpt }),
    ]));
  }
  async function renderTopic(params: RouteParams): Promise<void> {
    const request = ++renderId;
    const index = libraryIndexView(await loadLibrary());
    const meta = (index.topics || []).find((entry) => entry.id === params.id);
    const host = clear($("topic-content"));
    if (!meta) { $("topic-name").textContent = "未找到专题"; $("topic-description").textContent = ""; host.append(el("p", { class: "empty", text: "未找到此专题。" })); return; }
    const doc = topicFile(await loadLibraryFile(meta.file));
    if (request !== renderId || state.view !== "topic") return;
    $("topic-name").textContent = doc.label;
    $("topic-description").textContent = `${TOPIC_KINDS[doc.kind]} · ${meta.count} 篇${doc.continuous ? " · 按章节顺序阅读" : ""}`;
    if (doc.continuous) {
      const first = doc.chapters[0];
      if (first) {
        host.append(el("div", { class: "topic-start-wrap" }, button("从第一章开始", () =>
          navigate("read", { file: first.file }), {
          class: "common-button button-gold",
        })));
      }
    }
    pagedList(host, doc.chapters, (entry) => {
      const card = entryCard(entry);
      if (entry.topic) {
        card.prepend(el("span", {
          class: "pill",
          text: entry.topic.chapter_label,
        }));
      }
      return card;
    });
    if (doc.related?.length) {
      const related = el("div", { class: "related-content" },
        el("h3", { text: "相关短信与博客" }));
      host.append(related);
      pagedList(related, doc.related);
    }
  }
  function renderPersonal(): void {
    const snapshot = personal.snapshot();
    $("personal-note").textContent = personal.available ? "收藏与阅读位置保存在此浏览器，可导出备份。" : "此浏览器暂时无法保存记录，当前记录只在本次打开期间保留。";
    $("personal-favorites-count").textContent = `收藏（${snapshot.favorites.length}）`;
    $("personal-recent-count").textContent = `最近阅读（${snapshot.recent.length}）`;
    pagedList(clear($("personal-favorites")), snapshot.favorites, (entry) => {
      const card = entryCard(savedCard(entry), { saved: true });
      const action = card.querySelector(".favorite-button");
      action?.addEventListener("click", () => renderPersonal());
      return card;
    });
    pagedList(clear($("personal-recent")), snapshot.recent, (entry) =>
      entryCard(savedCard(entry), { saved: true })
    );
  }
  async function loadAllLines(
    entry: LibraryCardEntry,
  ): Promise<CompareLine[]> {
    const index = await loadCategoryIndex("lyrics");
    const found: LibraryCardEntry = cardEntries(index.bundles).find((item) =>
      item.file === entry.file
    ) || entry;
    const pages = found.pages?.length ? found.pages : [{ file: found.file }];
    const docs = await Promise.all(pages.map((page) => {
      if (!page.file) throw new Error("Catalogue page is missing a file.");
      return loadBundle(page.file);
    }));
    return docs.flatMap((document) =>
      (document.lines || []).map((line): CompareLine => ({ ...line }))
    );
  }
  async function renderCompare(params: RouteParams): Promise<void> {
    const request = ++renderId;
    const index = await loadCategoryIndex("lyrics");
    const bundles = cardEntries(index.bundles);
    const entry = bundles.find(
      (item) => item.file === params.file,
    );
    const group = entry && groupSongs(bundles).find((item) =>
      songKey(item) === songKey(entry)
    );
    const host = clear($("compare-lines"));
    if (!group || group.versions.length < 2) { compareData = null; $("compare-title").textContent = "多版本歌词对照"; $("compare-summary").textContent = ""; clear($("compare-left")); clear($("compare-right")); host.append(el("p", { class: "empty", text: "这首歌曲暂无可对照的其他版本。" })); return; }
    const left = entry;
    const rightCandidate = group.versions.find((x) => x.file === params.other)
      || group.versions.find((x) => x.file !== entry.file);
    if (!rightCandidate || !isCardLike(rightCandidate)) {
      compareData = null;
      host.append(el("p", {
        class: "empty",
        text: "这首歌曲暂无可对照的其他版本。",
      }));
      return;
    }
    const right = rightCandidate;
    const [a, b] = await Promise.all([
      loadAllLines(left),
      loadAllLines(right),
    ]);
    if (request !== renderId || state.view !== "compare") return;
    $("compare-title").textContent = bundleLabel(entry);
    const fillCompareSelect = (
      select: HTMLSelectElement,
      selected: string,
    ): void => {
      for (const [offset, version] of group.versions.entries()) {
        select.append(el("option", {
          value: version.file,
          text: `${versionLabel(version, offset)} · ${singerSummary(version)}`,
          selected: version.file === selected,
        }));
      }
    };
    fillCompareSelect(clear($("compare-left")), left.file);
    fillCompareSelect(clear($("compare-right")), right.file);
    compareData = { left, right, a, b };
    drawCompare();
  }
  function drawCompare(): void {
    if (!compareData) return;
    const rows = alignLyrics(compareData.a, compareData.b, { ignoreWhitespace: $("compare-whitespace").checked });
    const changes = rows.filter((x) => x.kind !== "same");
    $("compare-summary").textContent = `${rows.length} 组歌词 · ${changes.length} 处差异（包含原文与译文差异）`;
    const host = clear($("compare-lines"));
    for (const row of $("compare-only").checked ? changes : rows) {
      const label = { same: "相同", translation: "译文不同", changed: "原文不同", removed: "仅左侧", added: "仅右侧" }[row.kind];
      host.append(el("article", { class: `compare-row diff-${row.kind}` }, [
        el("span", { class: "diff-label", text: label }),
        ...[row.left, row.right].map((line) => el("div", { class: "compare-cell" }, line ? [
          el("p", { lang: "ja", text: line.source }), el("p", { class: "line-translation", text: line.translation || "暂无译文" }),
        ] : el("p", { class: "hint", text: "此版本没有对应段落" }))),
      ]));
    }
    if (!host.children.length) host.append(el("p", { class: "empty", text: "这两个版本没有匹配当前条件的差异。" }));
  }
  function cancelSearch(): void {
    searchId++;
    workerState.worker?.postMessage({ cancel: true });
    workerState.controller?.abort();
    $("search-cancel").disabled = true;
  }
  function drawSearch(): void {
    const host = clear($("search-results"));
    for (const result of searchResults.slice((searchPage - 1) * 20, searchPage * 20)) host.append(el("article", { class: "search-result card" }, [
      button(`${result.label} · 第 ${result.index} 行`, () => navigate("read", { file: result.file, p: result.p, l: result.line }), { class: "library-open" }),
      el("p", { class: "hint", text: categoryName(result.category) }),
      highlighted(result.source, "ja"), highlighted(result.translation || "暂无译文"),
    ]));
    renderPager($("search-pager"), searchPage, Math.max(1, Math.ceil(searchResults.length / 20)), (next) => { searchPage = next; drawSearch(); $("search-status").scrollIntoView(); });
  }
  function highlighted(value: unknown, lang = ""): HTMLParagraphElement {
    const node = el("p", { class: "search-snippet", ...(lang ? { lang } : {}) });
    const raw = String(value ?? "");
    if (!searchQuery) {
      node.textContent = raw;
      return node;
    }
    const lowerRaw = raw.toLowerCase();
    const lowerNeedle = searchQuery.toLowerCase();
    let cursor = 0;
    let offset = lowerRaw.indexOf(lowerNeedle, cursor);
    if (offset < 0) {
      node.textContent = raw;
      return node;
    }
    while (offset >= 0) {
      if (offset > cursor) node.append(document.createTextNode(raw.slice(cursor, offset)));
      node.append(el("mark", { text: raw.slice(offset, offset + searchQuery.length) }));
      cursor = offset + searchQuery.length;
      offset = lowerRaw.indexOf(lowerNeedle, cursor);
    }
    if (cursor < raw.length) node.append(document.createTextNode(raw.slice(cursor)));
    return node;
  }
  async function renderSearch(params: RouteParams): Promise<void> {
    cancelSearch();
    const request = searchId;
    const index = libraryIndexView(await loadLibrary());
    if (request !== searchId || state.view !== "search") return;
    $("search-query").value = params.q || ""; $("search-scope").value = params.scope || "all"; $("search-state").value = params.status || "";
    const select = clear($("search-idol")); select.append(el("option", { value: "", text: "全部偶像" }));
    for (const idol of index.idols || []) {
      select.append(el("option", {
        value: idol.code,
        text: idol.name_zh || idol.name_ja,
        selected: idol.code === params.idol,
      }));
    }
    searchResults = []; searchPage = 1; searchQuery = String(params.q || "").trim(); drawSearch();
    if (!searchQuery) { $("search-status").textContent = "输入日文或中文正文开始搜索。"; return; }
    const scope = params.scope || "all";
    const categories = scope === "all" ? [] : scope === "lyrics" ? ["lyrics"]
      : Object.values(CATEGORY_RULES).filter((x) => x.domain === scope).map((x) => x.id);
    const filters = { keyword: searchQuery, categories, idol: params.idol || "", status: params.status || "" };
    $("search-status").textContent = "正在搜索…"; $("search-cancel").disabled = false;
    const receive = (data: SearchWorkerResponse): void => {
      if (request !== searchId || state.view !== "search") return;
      if ("error" in data) {
        $("search-status").textContent = data.error;
        $("search-cancel").disabled = true;
        return;
      }
      const result = "result" in data ? data.result : data.progress;
      searchResults = result.results;
      searchSummary = `${result.total} 处匹配${result.total > 200 ? " · 展示前 200 处，请缩小搜索范围" : ""}`;
      $("search-status").textContent = "result" in data
        ? searchSummary
        : `正在搜索 ${result.scanned}/${result.shards} · 已找到 ${result.total} 处`;
      if ("result" in data) $("search-cancel").disabled = true;
      drawSearch();
    };
    try {
      if (typeof Worker === "function") {
        workerState.worker ||= new Worker(
          new URL("./search-worker.ts", import.meta.url),
          { type: "module" },
        );
        workerState.worker.onmessage = (
          { data }: MessageEvent<SearchWorkerResponse>,
        ): void => {
          if (data.id === request) receive(data);
        };
        workerState.worker.onerror = (): void =>
          receive({ id: request, error: "搜索暂时无法启动，请刷新后重试。" });
        workerState.worker.postMessage({
          id: request,
          root: new URL(dataUrl(""), location.href).href,
          filters,
        });
      } else {
        workerState.controller = new AbortController();
        const signal = workerState.controller.signal;
        const read = async (
          file: string,
          readSignal?: AbortSignal,
        ): Promise<unknown> => {
          const response = await fetch(dataUrl(file), {
            signal: readSignal,
            cache: "no-cache",
          });
          if (!response.ok) {
            throw new Error("搜索资料暂时无法载入。");
          }
          return response.json();
        };
        const manifest = await read("search/index.json", signal);
        const result = await searchCorpus({
          manifest,
          filters,
          signal,
          fetchShard: read,
          onProgress: (progress) => receive({ id: request, progress }),
        });
        receive({ id: request, result });
      }
    } catch (error) {
      if (
        request === searchId &&
        !(error instanceof DOMException && error.name === "AbortError")
      ) {
        receive({
          id: request,
          error: error instanceof Error ? error.message : String(error),
        });
      }
    }
  }
  async function afterRead(
    bundle: ReadBundleView,
    entry: LibraryCardEntry | null,
    params: RouteParams,
  ): Promise<void> {
    const current = entry || { ...bundle, file: state.read.file };
    const id = itemId(current);
    currentReading = { entry: current, id, p: state.read.bundlePage };
    if (lastVisit !== `${id}:${state.read.bundlePage}`) { personal.visit(bookmark(current)); lastVisit = `${id}:${state.read.bundlePage}`; }
    clear($("read-personal-actions")).append(favoriteButton(current));
    const position = personal.position(id);
    if (position?.line && position.line !== String(params.l || "")) $("read-personal-actions").append(button("继续上次阅读", () => openSaved(bookmark(current))));
    const related = clear($("read-related"));
    if (current.topic) {
      const topicRef = current.topic;
      related.append(button(`专题：${topicRef.label}`, () =>
        navigate("topic", { id: topicRef.id })
      ));
      try {
        if (!topicRef.file) return;
        const topic = topicFile(await loadLibraryFile(topicRef.file));
        if (state.view !== "read" || state.read.file !== current.file) return;
        const context = chapterContext<LibraryCardEntry>(topic, current.file);
        if (context.previous) {
          const previous = context.previous;
          related.append(button(`← ${previous.topic?.chapter_label || "上一章"}`,
            () => navigate("read", { file: previous.file })));
        }
        if (context.next) {
          const next = context.next;
          related.append(button(`${next.topic?.chapter_label || "下一章"} →`,
            () => navigate("read", { file: next.file })));
        }
      } catch (_) { /* Reading itself remains usable when a topic is unavailable. */ }
    }
    const codes = current.song
      ? (current.song.default_singers || []).map((idol) => idol.code)
      : current.participants || [];
    const index = libraryIndexView(await loadLibrary());
    if (state.view !== "read" || state.read.file !== current.file) return;
    const links = clear($("read-idol-links"));
    for (const code of codes) {
      const idol = (index.idols || []).find((item) => item.code === code);
      if (idol) links.append(profileLink(idol));
    }
    $("read-idols-block").hidden = !links.children.length;
  }
  function savePosition() {
    if (suppressPosition || !readingTouched || state.view !== "read" || !currentReading) return;
    const header = document.querySelector(".app-header");
    if (!(header instanceof HTMLElement)) return;
    const headerBottom = header.getBoundingClientRect().bottom;
    const lines = [...$("line-list").children].filter(
      (line): line is HTMLElement => line instanceof HTMLElement,
    );
    const visible = lines.find(
      (line) => line.getBoundingClientRect().bottom > headerBottom,
    );
    if (!visible) return;
    const key = visible.dataset.lineKey;
    if (key) {
      const current = currentReading;
      personal.savePosition(current.id, {
        file: current.entry.file,
        p: state.read.bundlePage,
        line: key,
      });
    }
  }
  function bindEvents(): () => void {
    const cleanups: (() => void)[] = [];
    const listen = <Target extends EventTarget, EventName extends string>(
      target: Target,
      type: EventName,
      listener: EventListenerOrEventListenerObject,
      options?: boolean | AddEventListenerOptions,
    ): void => {
      target.addEventListener(type, listener, options);
      cleanups.push(() => target.removeEventListener(type, listener, options));
    };
    listen($("idols-form"), "submit", (event) => {
      event.preventDefault();
      navigate("idols", { q: $("idols-query").value });
    });
    listen($("topics-form"), "submit", (event) => {
      event.preventDefault();
      navigate("topics", {
        q: $("topics-query").value,
        kind: $("topics-kind").value,
      });
    });
    listen($("topics-kind"), "change", () =>
      navigate("topics", {
        q: $("topics-query").value,
        kind: $("topics-kind").value,
      })
    );
    listen($("personal-clear"), "click", () => {
      if (confirm("清空最近阅读及阅读位置？收藏会保留。")) {
        personal.clearRecent();
        renderPersonal();
      }
    });
    listen($("personal-export"), "click", () => {
      const url = URL.createObjectURL(new Blob([personal.exportData()], { type: "application/json" }));
      const anchor = el("a", {
        href: url,
        download: "mltd-collections.json",
      });
      anchor.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    });
    listen($("personal-import"), "change", async () => {
      const input = $("personal-import");
      try {
        const file = input.files?.[0];
        if (!file) return;
        if (file.size > 2_000_000) throw new Error("这份备份过大。");
        if (!personal.importData(await file.text())) {
          toast("记录已导入，但此浏览器暂时无法长期保存。", "err");
        } else {
          toast("收藏备份已合并。", "ok");
          renderPersonal();
        }
      } catch (error) {
        toast(error instanceof Error ? error.message : String(error), "err");
      } finally {
        input.value = "";
      }
    });
    listen($("compare-only"), "change", () => drawCompare());
    listen($("compare-whitespace"), "change", () => drawCompare());
    listen($("compare-left"), "change", () =>
      navigate("compare", {
        file: $("compare-left").value,
        other: $("compare-right").value,
      })
    );
    listen($("compare-right"), "change", () =>
      navigate("compare", {
        file: $("compare-left").value,
        other: $("compare-right").value,
      })
    );
    listen($("search-form"), "submit", (event) => {
      event.preventDefault();
      const params = {
        q: $("search-query").value,
        scope: $("search-scope").value,
        idol: $("search-idol").value,
        status: $("search-state").value,
      };
      const next = `#search?${new URLSearchParams(params)}`;
      if (location.hash === next) renderSearch(params); else navigate("search", params);
    });
    listen($("search-cancel"), "click", () => {
      cancelSearch();
      $("search-status").textContent =
        `搜索已停止 · 已显示 ${searchResults.length} 处匹配，结果尚不完整。`;
    });
    listen(window, "scroll", () => {
      if (suppressPosition || state.view !== "read") return;
      readingTouched = true;
      if (positionTimer !== undefined) clearTimeout(positionTimer);
      positionTimer = setTimeout(savePosition, 350);
    }, { passive: true });
    listen(window, "pagehide", () => savePosition());
    listen(window, "storage", () => {
      personal.reload();
      if (state.view === "personal") renderPersonal();
    });
    return () => {
      if (positionTimer !== undefined) clearTimeout(positionTimer);
      cancelSearch();
      workerState.worker?.terminate();
      workerState.worker = null;
      workerState.controller = null;
      for (const cleanup of cleanups.splice(0)) cleanup();
    };
  }
  return {
    favoriteButton, profileLink, bindEvents,
    beforeRoute(view: string): void {
      savePosition();
      readingTouched = false;
      suppressPosition = true;
      if (positionTimer !== undefined) clearTimeout(positionTimer);
      renderId++;
      if (view !== "search") cancelSearch();
    },
    async afterRoute(params: RouteParams): Promise<void> {
      await new Promise<void>((resolve) =>
        requestAnimationFrame(() => resolve())
      );
      if (state.view === "read" && params.l) {
        const target = document.getElementById(`line-${encodeURIComponent(params.l)}`);
        if (target) {
          target.scrollIntoView({ block: "center" }); target.classList.add("target-line");
          const current = currentReading;
          if (current) {
            personal.savePosition(current.id, {
              file: current.entry.file,
              p: state.read.bundlePage,
              line: params.l,
            });
          }
        }
      }
      await new Promise<void>((resolve) =>
        requestAnimationFrame(() => resolve())
      );
      suppressPosition = false;
    },
    afterRead,
    render(view: string, params: RouteParams): Promise<void> | void {
      if (view === "idols") return renderIdols(params);
      if (view === "idol") return renderIdol(params);
      if (view === "topics") return renderTopics(params);
      if (view === "topic") return renderTopic(params);
      if (view === "personal") return renderPersonal();
      if (view === "compare") return renderCompare(params);
      if (view === "search") return renderSearch(params);
    },
  };
}
