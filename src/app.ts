// MLTD 翻译查阅站 —— 纯静态前端。
//
// 读取生成数据与完整图片；用户可用本机 GitHub Token 修改译文、标记需求或投稿汉化图。
//
// 路由用 hash：`#overview` / `#catalogue?category=` / `#read?file=&p=` / `#images` / `#settings`。
// `#read` 的 `file` 是 bundle 文件（多页 bundle 就是它的第一页文件），`p` 是 1 起算的
// 数据页号；分页只影响抓哪个页面文件，不改变"整包计数"的口径。

import {
  DataError,
  bundleBaseOfFile,
  bundleLabel,
  categoryOfBundleFile,
  clearCache,
  dataUrl,
  filterBundles,
  imageSrc,
  originalReference,
  loadBundle,
  loadCategoryIndex,
  loadImages,
  loadPortal,
  pageNumberOfFile,
  percentOf,
  progressPercent,
  resolveBundlePage,
} from "./lib/data.ts";
import { CATEGORY_RULES, CATEGORY_ORDER, IMAGE_CATEGORY_RULES, IMAGE_CATEGORY_ORDER } from "./lib/taxonomy.ts";
import { WriteError, getToken, setToken, verifyToken } from "./lib/github-write.ts";
import { commitEdit } from "./lib/relay-write.ts";
import { checkTranslationFormat, draftTranslation, getAiConfig, setAiConfig, testAiConnection } from "./lib/ai-draft.ts";
import { paginate } from "./lib/pagination.ts";
import { IMAGE_STATUSES, filterImageTasks, imageDisplayReady, imageStatus } from "./lib/images.ts";
import { displayImageBlob, loadDisplayImage } from "./lib/image-renderer.ts";
import { applyImageReviews, commitImageReview, loadImageReviews } from "./lib/image-review.ts";
import { applyImageSubmissions, loadImageSubmissions } from "./lib/image-submission.ts";
import { createImageSubmissionUi } from "./lib/image-submission-ui.ts";
import { countLines, readTotals } from "./lib/read-stats.ts";
import { $, clear, clearToastTimer, contrastInk, el, formatNumber, hideModal, renderRichText, svgIcon, toast } from "./lib/ui.ts";
import type { ElementProps } from "./lib/ui.ts";
import { groupSongs, primaryVersion, singerOptions, singerSummary, songKey, versionLabel, versionsOf } from "./lib/songs.ts";
import { CAST_TYPES, castType, filterSongPresentation, matchingVersions } from "./lib/library.ts";
import { createLibraryUi } from "./lib/library-ui.ts";
import type {
  BundleData,
  BundleFilters,
  BundlePage,
  BundleRecord,
  BundleSort,
  CategoryIndex,
  ImageIndex,
  PortalData,
} from "./lib/data.ts";
import type {
  CategoryId,
  ImageCategoryId,
} from "./lib/taxonomy.ts";
import type {
  FilterableImageTask,
  ImageOriginalFilter,
  ImageSortId,
  ImageStatusFilter,
  ImageTaskSide,
} from "./lib/image-types.ts";
import type {
  ImageReviewDecision,
  ImageReviewTask,
  VerifyTokenResult,
} from "./lib/write-types.ts";
import type {
  ImageSubmissionUiOptions,
  ImageSubmissionUiTask,
} from "./lib/image-submission-ui.ts";
import type {
  LibraryCardEntry,
  PortalTestHooks,
  ReadBundleLine,
  ReadBundleView,
  RouteParams,
  ViewName,
} from "./ui-types.ts";
import type { SongCastType, SongFilters } from "./lib/library.ts";
import type { SongEntry } from "./lib/songs.ts";
import type { Counts, EditTarget, Idol } from "./types.ts";
import { errorMessage, isRecord } from "./types.ts";

const PAGE_SIZE_CATALOGUE = 24;
const PAGE_SIZE_READ = 200;
const THEME_STORAGE_KEY = "mltd.theme";
const THEME_ORDER = ["system", "light", "dark"] as const;
const THEME_LABELS = {
  system: "主题：自动",
  light: "主题：浅色",
  dark: "主题：深色",
} as const;
const THEME_ICONS = {
  system: "contrast",
  light: "sun",
  dark: "moon",
} as const;

type ThemePreference = (typeof THEME_ORDER)[number];
type LightboxMode = "compare" | "original" | "localized";
type EditingStatus = ReadBundleLine["status"];
type NavigationParams = Record<
  string,
  string | number | boolean | null | undefined
>;

interface AppSource {
  repo: string;
  ref: string;
  commit: string;
  head?: string;
  manifest_generated_at?: string;
}

interface AppCategorySummary {
  id: CategoryId;
  domain: string;
  name: string;
  icon: string;
  unit: string;
  entry: string;
  bundles: number;
  files: number;
  total: number;
  translated: number;
  not_needed: number;
}

interface AppDomainSummary {
  id: string;
  name: string;
  icon: string;
  total: number;
  translated: number;
  not_needed: number;
}

interface AppPortal extends Omit<PortalData, "categories" | "domains"> {
  generated_at?: string;
  image_base?: string;
  sources?: {
    assets: AppSource;
    client: AppSource;
    portal?: { repo?: string; commit?: string };
  };
  releases?: {
    assets?: { asset_version?: string } | null;
    client?: { client_version?: string } | null;
  };
  categories?: AppCategorySummary[];
  domains?: AppDomainSummary[];
}

interface AppImageIndex extends Omit<ImageIndex, "tasks"> {
  tasks?: AppImageTask[];
  texture_count?: number;
  inventory_bundle_count?: number;
  thumbnail_bundle_count?: number;
  coverage?: { available?: boolean };
}

interface CatalogueFilters extends Omit<
  BundleFilters,
  "sort" | "status" | "channel" | "keyword"
> {
  sort: BundleSort;
  status: string;
  channel: string;
  keyword: string;
  groupSongs: boolean;
  attribute: string;
  cast: SongCastType | "";
}

type AppCatalogueEntry = BundleRecord & LibraryCardEntry;

interface AppCatalogueState {
  category: CategoryId;
  bundles: AppCatalogueEntry[];
  page: number;
  filters: CatalogueFilters;
}

interface AppReadState {
  file: string;
  urlFile: string;
  bundle: ReadBundleView | null;
  loadedFile: string;
  bundlePage: number;
  entry: LibraryCardEntry | null;
  pages: AppBundlePage[];
  pageInfo: AppBundlePage | null;
  baseline: Counts | null;
  renderId: number;
  page: number;
  totalPages: number;
  filters: {
    keyword: string;
    status: string;
    display: string;
    size: string;
    highlight: boolean;
  };
}

interface AppBundlePage extends BundlePage {
  first_index?: number;
  last_index?: number;
}

interface ImageReviewUndo {
  task: ImageReviewTask & AppImageTask;
  previous: ImageReviewDecision | null;
  decision: ImageReviewDecision | null;
}

interface AppImagesState {
  data: AppImageIndex | null;
  loading: Promise<AppImageIndex> | null;
  filteredRows: AppImageTask[];
  category: ImageCategoryId | "all";
  status: ImageStatusFilter;
  original: ImageOriginalFilter;
  keyword: string;
  sort: ImageSortId;
  page: number;
  reviewBusy: boolean;
  reviewUndo: ImageReviewUndo | null;
  reviewMessage: string;
}

interface AppCategoryIndex extends Omit<CategoryIndex, "bundles"> {
  category: string;
  total_bundles: number;
  bundles: Array<BundleRecord & LibraryCardEntry>;
}

interface ReadTarget {
  entry: AppCatalogueEntry | null;
  pages: AppBundlePage[];
  page: number;
  info: AppBundlePage | null;
  file: string;
  bundleFile: string;
}

interface AppImageTask extends FilterableImageTask {
  task_id: string;
  kind: string;
  width: number;
  height: number;
}

interface EditingState {
  itemKey: string;
  value: string;
  status: EditingStatus;
}

interface AppLightboxState {
  task: AppImageTask;
  downloads: string[];
  mode: LightboxMode;
}

interface AppState {
  portal: AppPortal | null;
  view: ViewName;
  domain: string;
  songKeyword: string;
  songIdol: string;
  songAttribute: string;
  songCast: SongCastType | "";
  songGrouped: boolean;
  songPage: number;
  songRenderId: number;
  writeStatus: VerifyTokenResult | null;
  catalogue: AppCatalogueState;
  read: AppReadState;
  editing: EditingState | null;
  images: AppImagesState;
  lightbox: AppLightboxState | null;
}

const state: AppState = {
  portal: null,
  view: "overview",
  domain: "all",
  songKeyword: "",
  songIdol: "",
  songAttribute: "",
  songCast: "",
  songGrouped: true,
  songPage: 1,
  songRenderId: 0,
  writeStatus: null,
  catalogue: { category: "lyrics", bundles: [], page: 1, filters: { idol: "", status: "", channel: "", keyword: "", sort: "default", groupSongs: true, attribute: "", cast: "" } },
  read: {
    // `file` 是当前 bundle 的规范文件；`urlFile` 是 URL 里那个 file（原样带回，不在渲染中改写 URL）。
    file: "",
    urlFile: "",
    bundle: null,
    loadedFile: "",
    // 数据页（bundle 分页）：page 是本视图内的行分页，bundlePage 是数据页号。
    bundlePage: 1,
    entry: null,
    pages: [],
    pageInfo: null,
    baseline: null,
    renderId: 0,
    page: 1,
    totalPages: 1,
    filters: { keyword: "", status: "", display: "both", size: "normal", highlight: true },
  },
  editing: null,
  images: { data: null, loading: null, filteredRows: [], category: "all", status: "all", original: "all", keyword: "", sort: "default", page: 1, reviewBusy: false, reviewUndo: null, reviewMessage: "" },
  lightbox: null,
};

function isCategoryId(value: string): value is CategoryId {
  return Object.hasOwn(CATEGORY_RULES, value);
}

function isBundleSort(value: string): value is BundleSort {
  return ["default", "progress-asc", "progress-desc", "size-desc", "name"]
    .includes(value);
}

function asAppPortal(portal: PortalData): AppPortal {
  if (!isAppPortal(portal)) {
    throw new DataError("invalid_portal", "数据入口的来源或分类结构不完整，请重新拉取数据。");
  }
  return portal;
}

function isAppSource(value: unknown): value is AppSource {
  return isRecord(value) &&
    ["repo", "ref", "commit"].every((key) => typeof value[key] === "string") &&
    ["head", "manifest_generated_at"].every((key) => value[key] === undefined || typeof value[key] === "string");
}

function isAppPortal(value: PortalData): value is AppPortal {
  if (!isRecord(value)) return false;
  if (["generated_at", "image_base"].some((key) => value[key] !== undefined && typeof value[key] !== "string")) return false;
  const categories = value.categories;
  if (categories !== undefined && (!Array.isArray(categories) || !categories.every((category) =>
    isRecord(category) && typeof category.id === "string" && isCategoryId(category.id) &&
    ["domain", "name", "icon", "unit", "entry"].every((key) => typeof category[key] === "string") &&
    ["bundles", "files", "total", "translated", "not_needed"].every((key) => typeof category[key] === "number")))) return false;
  const domains = value.domains;
  if (domains !== undefined && (!Array.isArray(domains) || !domains.every((domain) =>
    isRecord(domain) && ["id", "name", "icon"].every((key) => typeof domain[key] === "string") &&
    ["total", "translated", "not_needed"].every((key) => typeof domain[key] === "number")))) return false;
  const sources = value.sources;
  if (sources !== undefined) {
    if (!isRecord(sources) || !isAppSource(sources.assets) || !isAppSource(sources.client)) return false;
    const portalSource = sources.portal;
    if (portalSource !== undefined && (!isRecord(portalSource) ||
      ["repo", "commit"].some((key) => portalSource[key] !== undefined && typeof portalSource[key] !== "string"))) return false;
  }
  const releases = value.releases;
  if (releases !== undefined) {
    if (!isRecord(releases)) return false;
    for (const [kind, field] of [["assets", "asset_version"], ["client", "client_version"]] as const) {
      const release = releases[kind];
      if (release !== undefined && release !== null && (!isRecord(release) ||
        (release[field] !== undefined && typeof release[field] !== "string"))) return false;
    }
  }
  return true;
}

function isCatalogueEntry(
  entry: BundleRecord,
): entry is BundleRecord & LibraryCardEntry {
  return typeof entry.file === "string" &&
    typeof entry.category === "string";
}

async function loadAppCategoryIndex(
  category: string | CategoryId,
): Promise<AppCategoryIndex> {
  const index = await loadCategoryIndex(category);
  return {
    ...index,
    category: String(index.category || category),
    total_bundles: Number(index.total_bundles || 0),
    bundles: (index.bundles || []).filter(isCatalogueEntry),
  };
}

async function loadAppBundle(file: string): Promise<ReadBundleView> {
  const document = await loadBundle(file);
  const bundle = String(document.bundle || "");
  const category = String(
    document.category || categoryOfBundleFile(file),
  );
  const { versions, ...base } = document;
  const catalogueVersions = versions?.filter(isCatalogueEntry);
  return {
    ...base,
    bundle,
    file,
    category,
    ...(catalogueVersions ? { versions: catalogueVersions } : {}),
  };
}

function isAppImageTask(value: unknown): value is AppImageTask {
  if (!isRecord(value)) return false;
  return typeof value.task_id === "string" &&
    typeof value.kind === "string" &&
    typeof value.width === "number" &&
    typeof value.height === "number";
}

async function loadAppImages(): Promise<AppImageIndex> {
  const data = await loadImages();
  return {
    ...data,
    tasks: (data.tasks || []).filter(isAppImageTask),
  };
}

function isSubmissionImageTask(
  task: FilterableImageTask,
): task is FilterableImageTask & ImageSubmissionUiTask &
  AppImageTask {
  return typeof task.original_sha256 === "string" &&
    typeof task.original_url === "string" &&
    typeof task.task_id === "string" &&
    typeof task.kind === "string" &&
    typeof task.width === "number" &&
    typeof task.height === "number";
}

function isReviewImageTask(
  task: AppImageTask,
): task is AppImageTask & ImageReviewTask {
  return typeof task.original_sha256 === "string";
}

function categoryRule(value: string | undefined) {
  return value && isCategoryId(value) ? CATEGORY_RULES[value] : null;
}

function isImageCategory(value: string): value is ImageCategoryId {
  return Object.hasOwn(IMAGE_CATEGORY_RULES, value);
}

function isImageStatusFilter(value: string): value is ImageStatusFilter {
  return value === "all" ||
    value === "submitted" ||
    value === "unlocalized" ||
    Object.hasOwn(IMAGE_STATUSES, value);
}

function isOriginalFilter(value: string): value is ImageOriginalFilter {
  return value === "all" || value === "available" || value === "missing";
}

function isImageSort(value: string): value is ImageSortId {
  return value === "default" || value === "name" || value === "size";
}

function assetsSource(portal: AppPortal): AppSource {
  const source = portal.sources?.assets;
  if (!source) {
    throw new DataError("invalid_sources", "数据缺少资源仓库信息。");
  }
  return source;
}

function submissionElement<Tag extends keyof HTMLElementTagNameMap>(
  tag: Tag,
  attributes: {
    class?: string;
    type?: string;
    disabled?: boolean;
    text?: string;
    onclick?: () => void | Promise<void>;
    [key: string]: unknown;
  },
): HTMLElementTagNameMap[Tag] {
  const props: ElementProps = {};
  if (typeof attributes.class === "string") props.class = attributes.class;
  if (typeof attributes.type === "string") props.type = attributes.type;
  if (typeof attributes.disabled === "boolean") {
    props.disabled = attributes.disabled;
  }
  if (typeof attributes.text === "string") props.text = attributes.text;
  if (typeof attributes.onclick === "function") {
    props.onclick = () => {
      void attributes.onclick?.();
    };
  }
  return el(tag, props);
}

function imageSubmissionState(): ImageSubmissionUiOptions["state"] {
  const view = {
    get images() {
      const data = state.images.data;
      if (!data) throw new Error("图片数据尚未载入。");
      return {
        get reviewBusy(): boolean {
          return state.images.reviewBusy;
        },
        set reviewBusy(value: boolean) {
          state.images.reviewBusy = value;
        },
        data: {
          tasks: (data.tasks || []).filter(isSubmissionImageTask),
        },
        get reviewUndo(): unknown {
          return state.images.reviewUndo;
        },
        set reviewUndo(value: unknown) {
          state.images.reviewUndo = value === null
            ? null
            : state.images.reviewUndo;
        },
        get reviewMessage(): string {
          return state.images.reviewMessage;
        },
        set reviewMessage(value: string) {
          state.images.reviewMessage = value;
        },
      };
    },
    get portal() {
      const portal = state.portal;
      if (!portal) throw new Error("门户数据尚未载入。");
      const assets = assetsSource(portal);
      return {
        sources: {
          assets: {
            repo: assets.repo,
            ref: assets.ref,
          },
        },
      };
    },
  };
  return view;
}

let imageObserver: IntersectionObserver | null = null;
let lastLightboxTrigger: HTMLElement | null = null;
const imageThumbLoaders = new WeakMap<Element, () => void>();

// ------------------------------------------------------------------ 主题与导航抽屉

function isThemePreference(value: unknown): value is ThemePreference {
  return typeof value === "string" &&
    THEME_ORDER.some((preference) => preference === value);
}

function getThemePreference(): ThemePreference {
  try {
    const saved = localStorage.getItem(THEME_STORAGE_KEY);
    return isThemePreference(saved) ? saved : "system";
  } catch (_) {
    return "system";
  }
}

function resolveTheme(pref: ThemePreference): "light" | "dark" {
  if (pref === "light" || pref === "dark") return pref;
  return window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

function applyThemePreference(
  pref: ThemePreference,
  { persist = false }: { persist?: boolean } = {},
): void {
  const normalized: ThemePreference = isThemePreference(pref) ? pref : "system";
  const resolved = resolveTheme(normalized);
  const meta = document.querySelector('meta[name="color-scheme"]');
  if (meta) {
    meta.setAttribute("content", normalized === "light" || normalized === "dark" ? normalized : "light dark");
  }
  document.documentElement.dataset.theme = resolved;
  document.documentElement.dataset.themePref = normalized;
  document.documentElement.style.colorScheme = resolved;
  if (persist) {
    try { localStorage.setItem(THEME_STORAGE_KEY, normalized); } catch (_) { /* 隐私模式忽略 */ }
  }
  const button = $("theme-toggle");
  if (button) {
    clear(button);
    button.append(svgIcon(THEME_ICONS[normalized], { size: 14 }), el("span", { text: THEME_LABELS[normalized] }));
    button.setAttribute("aria-label", `切换配色主题（当前：${THEME_LABELS[normalized]}）`);
  }
}

function cycleTheme(): void {
  const current = getThemePreference();
  const next = THEME_ORDER[
    (THEME_ORDER.indexOf(current) + 1) % THEME_ORDER.length
  ] || "system";
  applyThemePreference(next, { persist: true });
}

function setMobileNavOpen(open: boolean): void {
  const nav = $("header-nav");
  const toggle = $("nav-menu-toggle");
  if (!nav || !toggle) return;
  nav.classList.toggle("open", Boolean(open));
  toggle.setAttribute("aria-expanded", String(Boolean(open)));
}

// ------------------------------------------------------------------ 路由

const libraryUi = createLibraryUi({ $, el, clear, navigate, renderPager, toast, renderSongCard, state });
const imageSubmissionUi = createImageSubmissionUi({
  $,
  el: submissionElement,
  state: imageSubmissionState(),
  getToken,
  toast,
  loadDisplayImage,
  onOpen: closeLightbox,
  refresh: async () => {
    if (state.view === "images") {
      await renderImages(parseRoute().params);
    } else {
      renderImageReviewFeedback();
    }
  },
});

function navigate(view: string, params: NavigationParams = {}): void {
  setMobileNavOpen(false);
  // 路径直接写在 hash 里更好读（`file=bundles/system_ui/x.json`），URLSearchParams 会把 `/`
  // 转义成 %2F，这里只把 `/` 还原回去；其余字符保持转义。
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === null || value === undefined) continue;
    search.set(key, String(value));
  }
  const query = search.toString().replace(/%2F/gi, "/");
  location.hash = query ? `#${view}?${query}` : `#${view}`;
}

function parseRoute(): { view: string; params: RouteParams } {
  const raw = location.hash.replace(/^#/, "") || "overview";
  const [view, query = ""] = raw.split("?");
  return { view: view || "overview", params: Object.fromEntries(new URLSearchParams(query)) };
}

const VIEW_NAMES: readonly ViewName[] = [
  "overview",
  "catalogue",
  "read",
  "images",
  "settings",
  "idols",
  "idol",
  "topics",
  "topic",
  "personal",
  "compare",
  "search",
];

function isViewName(value: string): value is ViewName {
  return VIEW_NAMES.some((view) => view === value);
}

const VIEW_RIBBON_TITLES: Readonly<Record<ViewName, string>> = {
  overview: "PORTAL",
  catalogue: "ARCHIVE",
  read: "READER",
  idols: "IDOL",
  idol: "IDOL",
  topics: "STORY",
  topic: "STORY",
  search: "SEARCH",
  personal: "MY LIST",
  compare: "LYRICS",
  images: "GALLERY",
  settings: "SETTINGS",
};

const STORY_HEADER_VIEWS = new Set<ViewName>([
  "read",
  "idols",
  "idol",
  "topics",
  "topic",
  "compare",
  "personal",
]);

function activeNavId(view: ViewName): string {
  if (view === "idol") return "idols";
  if (view === "topic") return "topics";
  if (view === "read" || view === "compare") return "catalogue";
  return view;
}

function idolGroupClass(type: string | null | undefined): string {
  if (type === "Princess") return "g1";
  if (type === "Fairy") return "g2";
  if (type === "Angel") return "g3";
  return "";
}

async function applyRoute(): Promise<void> {
  setMobileNavOpen(false);
  const { view, params } = parseRoute();
  const nextView: ViewName = isViewName(view) ? view : "overview";
  libraryUi.beforeRoute(nextView);
  state.view = nextView;
  for (const section of document.querySelectorAll<HTMLElement>(".view")) {
    section.hidden = true;
  }
  $(`view-${state.view}`).hidden = false;

  const isStoryHeader = STORY_HEADER_VIEWS.has(state.view);
  $("hero-ribbon-text").textContent = VIEW_RIBBON_TITLES[state.view];
  const heroHeader = $("hero-header");
  heroHeader.classList.toggle("story-header", isStoryHeader);
  heroHeader.classList.toggle("system-header", !isStoryHeader);
  const heroHeaderBg = $("hero-header-bg");
  heroHeaderBg.classList.toggle("story-header__bg", isStoryHeader);
  heroHeaderBg.classList.toggle("system-header__bg", !isStoryHeader);

  const navId = activeNavId(state.view);
  for (const button of document.querySelectorAll<HTMLElement>(".nav-btn")) {
    const isActive = button.dataset.nav === navId;
    button.classList.toggle("active", isActive);
    if (isActive) button.setAttribute("aria-current", "page");
    else button.removeAttribute("aria-current");
  }
  for (const link of document.querySelectorAll<HTMLElement>(".footer-navi__item--link")) {
    const isActive = link.dataset.nav === navId;
    link.classList.toggle("now", isActive);
    if (isActive) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  const active = document.activeElement;
  if (
    active instanceof HTMLElement &&
    active.classList.contains("nav-btn") &&
    active.dataset.nav !== navId
  ) {
    active.blur();
  }

  if (state.view === "overview") await renderOverview();
  else if (state.view === "catalogue") await renderCatalogue(params);
  else if (state.view === "read") await renderRead(params);
  else if (state.view === "images") await renderImages(params);
  else if (state.view === "settings") await renderSettings();
  else await libraryUi.render(state.view, params);
  window.scrollTo({ top: 0 });
  await libraryUi.afterRoute(params);
}

// ------------------------------------------------------------------ 顶部

function renderHeader() {
  const portal = state.portal;
  if (!portal) return;
  const totals = portal.totals || {};
  $("header-subtitle").textContent =
    `${totals.bundles || 0} 个资源 · ${formatNumber(totals.total || 0)} 行 · 已译 ${formatNumber(totals.translated || 0)}（${totals.progress_percent ?? 0}%）`;
  // 直接读 localStorage，而不是缓存到 state：Token 可能是别的标签页或上次会话留下的。
  const token = getToken();
  const chip = $("write-chip");
  if (token) {
    const label = state.writeStatus?.login ? `@${state.writeStatus.login}` : "已配置 Token";
    chip.textContent = `${label} · 可写`;
    chip.className = "write-chip on";
    chip.title = "行内修改会直接用这个 Token 提交到数据仓库";
  } else {
    chip.textContent = "只读";
    chip.className = "write-chip";
    chip.title = "未配置 GitHub Token，只能查看；在「设置」里配置后可单行修改";
  }
}

function statBox(
  label: string,
  value: number | undefined,
  kind = "",
): HTMLDivElement {
  return el("div", { class: `stat ${kind}`.trim() }, [el("b", { text: formatNumber(value) }), el("span", { text: label })]);
}

// ------------------------------------------------------------------ 概览

async function renderOverview(): Promise<void> {
  const portal = state.portal ?? asAppPortal(await loadPortal());
  state.portal = portal;
  renderHeader();
  const totals = portal.totals || {};

  $("hero-meta").textContent = [
    `内容更新于 ${portal.generated_at ? new Date(portal.generated_at).toLocaleString("zh-CN") : "未知时间"}`,
  ].filter(Boolean).join(" · ");

  $("hero-progress").style.width = `${Math.min(100, Number(totals.progress_percent) || 0)}%`;
  $("hero-progress-value").textContent = `${totals.progress_percent ?? 0}%`;
  clear($("stat-row")).append(
    statBox("总行数", totals.total),
    statBox("已确认", totals.translated, "accepted"),
    statBox("待确认", totals.pending, "pending"),
    statBox("未翻译", totals.untranslated, "untranslated"),
    // 原文非日文（英文歌词）且没有译文：不算未翻译，也不占进度分母
    statBox("无需翻译", totals.not_needed || 0, "not_needed"),
    statBox("资源数", totals.bundles),
  );

  const tabs = clear($("domain-tabs"));
  const domains: AppDomainSummary[] = [
    { id: "all", name: "全部", icon: "", total: 0, translated: 0, not_needed: 0 },
    ...(portal.domains || []),
  ];
  for (const domain of domains) {
    tabs.append(el("button", {
      class: `domain-tab${state.domain === domain.id ? " active" : ""}`,
      type: "button",
      text: `${domain.icon ? `${domain.icon} ` : ""}${domain.name}`,
      onclick: () => { state.domain = domain.id; renderOverview(); },
    }));
  }

  const grid = clear($("category-grid"));
  const visible = (portal.categories || []).filter((category) => {
    if (state.domain !== "all" && category.domain !== state.domain) return false;
    return category.total > 0 || category.bundles > 0;
  });
  const emptyHint = $("category-empty");
  emptyHint.hidden = visible.length > 0;
  emptyHint.textContent = state.domain === "all"
    ? "这次生成的数据里没有任何分类内容。"
    : `${state.domain} 这个领域在这次生成的数据里没有内容，换个分类看看。`;
  for (const category of visible) {
    const percent = progressPercent(category);
    grid.append(el("button", {
      class: "category-card",
      type: "button",
      onclick: () => navigate("catalogue", { category: category.id }),
    }, [
      el("div", { class: "cat-head" }, [
        el("span", { class: "cat-icon", text: category.icon || "" }),
        el("span", { class: "cat-name", text: category.name }),
      ]),
      el("div", { class: "hint", text: CATEGORY_RULES[category.id]?.description || "" }),
      el("div", { class: "progress-track" }, el("div", { class: "progress-fill", style: `width:${percent}%` })),
      el("div", { class: "cat-counts" }, [
        el("span", { text: `${category.bundles} 个资源 · ${formatNumber(category.total)} 行` }),
        el("span", { text: `${percent}%` }),
      ]),
    ]));
  }

  await renderSongGrid();
}

async function renderSongGrid(): Promise<void> {
  const renderId = ++state.songRenderId;
  const empty = $("song-grid-empty");
  let index;
  try {
    index = await loadAppCategoryIndex("lyrics");
  } catch (error) {
    if (renderId !== state.songRenderId) return;
    clear($("song-grid"));
    clear($("song-grid-pager"));
    $("song-grid-count").textContent = "";
    empty.hidden = false;
    empty.textContent = `歌曲索引无法载入：${errorMessage(error)}`;
    return;
  }
  if (renderId !== state.songRenderId) return;
  const bundles = index.bundles || [];
  const idolSelect = clear($("song-idol"));
  idolSelect.append(el("option", { value: "", text: "全部偶像" }));
  const idols = singerOptions(bundles);
  if (state.songIdol && !idols.some((idol) => idol.code === state.songIdol)) state.songIdol = "";
  for (const idol of idols) idolSelect.append(el("option", {
    value: idol.code, text: idol.name_zh || idol.name_ja, selected: state.songIdol === idol.code,
  }));
  $("song-group").checked = state.songGrouped;
  $("song-attribute").value = state.songAttribute;
  $("song-cast").value = state.songCast;
  const filters: SongFilters = {
    idol: state.songIdol,
    attribute: state.songAttribute,
    cast: state.songCast,
  };
  const songs = filterSongPresentation(filterBundles(state.songGrouped ? groupSongs(bundles) : bundles,
    { keyword: state.songKeyword, idol: state.songIdol }), filters).sort((a, b) =>
      (Number(a.song?.mst_song_id) || Infinity) - (Number(b.song?.mst_song_id) || Infinity)
      || bundleLabel(a).localeCompare(bundleLabel(b), "ja"));
  const totalPages = Math.max(1, Math.ceil(songs.length / PAGE_SIZE_CATALOGUE));
  state.songPage = Math.min(Math.max(1, state.songPage), totalPages);
  const pageRows = songs.slice((state.songPage - 1) * PAGE_SIZE_CATALOGUE, state.songPage * PAGE_SIZE_CATALOGUE);
  const versions = songs.reduce((sum, song) => sum + versionsOf(song).length, 0);
  $("song-grid-count").textContent = state.songGrouped
    ? `${songs.length} 首歌曲 · ${versions} 个歌词版本 · 展开歌曲可选择版本`
    : `${songs.length} 个歌词版本 · 同曲的版本分别展示`;
  const grid = clear($("song-grid"));
  empty.hidden = songs.length > 0;
  if (!songs.length) empty.textContent = "没有匹配的歌曲。";
  for (const song of pageRows) grid.append(renderSongCard(song, state.songIdol, false, filters));
  renderPager($("song-grid-pager"), state.songPage, totalPages, (next) => {
    state.songPage = next;
    renderSongGrid();
  });
}

function renderSongCard(
  song: SongEntry,
  idol = "",
  compact = false,
  filters: SongFilters = {},
): HTMLElement {
  const matching = matchingVersions(song, { ...filters, idol });
  const primary = matching[0] || primaryVersion(song, idol) || song;
  const versions = versionsOf(song);
  const percent = progressPercent(song);
  const groupClass = idolGroupClass(primary.song?.type);
  const card = el("article", { class: `song-card${compact ? " song-list-card" : ""}` },
    el("button", { class: "song-open", type: "button", onclick: () => navigate("read", { file: primary.file }) }, [
      el("div", { class: "song-head-row" }, [
        groupClass ? el("span", { class: `idol-group ${groupClass} idol-emblem-wrap idol-emblem-wrap--sm`, "aria-hidden": "true" },
          el("span", { class: "idol-group__logo" })) : null,
        el("div", { class: "song-name", lang: "ja", text: bundleLabel(primary) }),
      ]),
      el("div", { class: "song-sub", text: [primary.song?.type, CAST_TYPES[castType(primary)], `${versions.length} 个歌词版本`].filter(Boolean).join(" · ") }),
      el("div", { class: "song-sub song-cast", text: `默认演唱：${singerSummary(primary)}` }),
      idol ? el("span", { class: "pill", text: `${primary.song?.default_singers?.find((singer) => singer.code === idol)?.name_zh || "所选偶像"}参与演唱` }) : null,
      (filters.attribute || filters.cast) ? el("span", { class: "pill", text: `${matching.length} 个版本符合筛选` }) : null,
      el("div", { class: "progress-track" }, el("div", { class: "progress-fill", style: `width:${percent}%` })),
      el("div", { class: "song-foot" }, [
        el("span", { text: `${versions.length > 1 ? "各版本合计 · " : ""}${song.translated}/${song.total} 句` }),
        el("span", { text: `${percent}%` }),
      ]),
    ]));
  if (versions.length > 1) {
    card.append(el("details", { class: "song-versions" }, [
      el("summary", { text: `展开 ${versions.length} 个版本` }),
      el("div", { class: "song-version-list" }, versions.map((version, index) =>
        el("button", { type: "button", class: "song-version", onclick: () => navigate("read", { file: version.file }) }, [
          el("span", { text: `${versionLabel(version, index)} · ${progressPercent(version)}%` }),
          el("span", { class: "hint", text: singerSummary(version) }),
        ]))),
    ]));
  }
  const actions = el("div", { class: "library-actions" }, libraryUi.favoriteButton(primary));
  if (versions.length > 1) actions.append(el("button", { type: "button", class: "btn btn-ghost", text: "版本对照", onclick: () => navigate("compare", { file: primary.file }) }));
  card.append(actions);
  return card;
}

// ------------------------------------------------------------------ 索引浏览

/// 筛选下拉里带上当前分类的真实数量，让人一眼看出筛完还剩多少：
/// 「未翻译（1,067 行 · 12 个资源）」。数量基于**当前已加载的分类**，不跨分类瞎算。
type LabelBundle = BundleRecord & SongEntry;

function labelStatusOptions(
  bundles: readonly LabelBundle[],
): void {
  const unit = state.catalogue.category === "lyrics"
    ? (state.catalogue.filters.groupSongs ? "首歌曲" : "个歌词版本") : "个资源";
  const count = (
    predicate: (bundle: LabelBundle) => boolean,
  ): number => bundles.filter(predicate).length;
  const sum = (
    pick: (bundle: LabelBundle) => number | undefined,
  ): number => bundles.reduce(
    (total, bundle) => total + Number(pick(bundle) || 0),
    0,
  );
  const labels: Readonly<Record<string, string>> = {
    "": `全部（${formatNumber(bundles.length)} 个资源）`,
    untranslated: `未翻译（${formatNumber(sum((b) => Number(b.untranslated || 0)))} 行 · ${formatNumber(count((b) => Number(b.untranslated || 0) > 0))} 个资源）`,
    pending: `待确认（${formatNumber(sum((b) => Number(b.pending || 0)))} 行 · ${formatNumber(count((b) => Number(b.pending || 0) > 0))} 个资源）`,
    complete: `已翻译（全部译完 · ${formatNumber(count((b) => b.untranslated === 0 && b.pending === 0))} 个资源）`,
  };
  for (const option of $("filter-status").options) {
    const label = labels[option.value];
    if (label !== undefined) option.textContent = label.replaceAll("个资源", unit);
  }
  const client = count((bundle) => (bundle.channel || "assets") === "client");
  for (const option of $("filter-channel").options) {
    if (option.value === "") option.textContent = `全部来源（${formatNumber(bundles.length)} 个资源）`;
    else if (option.value === "client") option.textContent = `Client 仓（客户端清单 · ${formatNumber(client)} 个资源）`;
    else option.textContent = `Assets 仓（译文 · ${formatNumber(bundles.length - client)} 个资源）`;
  }
}

async function renderCatalogue(params: RouteParams = {}): Promise<void> {
  const portal = state.portal ?? asAppPortal(await loadPortal());
  state.portal = portal;
  if (params.category && isCategoryId(params.category)) {
    state.catalogue.category = params.category;
  }
  if (params.status) state.catalogue.filters.status = params.status;
  if (params.sort && isBundleSort(params.sort)) {
    state.catalogue.filters.sort = params.sort;
  }
  const { category } = state.catalogue;

  const select = clear($("filter-category"));
  for (const id of CATEGORY_ORDER) {
    const entry = (portal.categories || []).find((item) => item.id === id);
    if (!entry || (!entry.total && !entry.bundles)) continue;
    select.append(el("option", { value: id, text: `${entry.icon} ${entry.name}`, selected: id === category }));
  }

  const index = await loadAppCategoryIndex(category);
  state.catalogue.bundles = index.bundles || [];
  const lyrics = category === "lyrics";
  const presentation = lyrics && state.catalogue.filters.groupSongs ? groupSongs(state.catalogue.bundles) : state.catalogue.bundles;
  $("filter-song-group-field").hidden = !lyrics;
  $("filter-song-attribute-field").hidden = !lyrics;
  $("filter-song-cast-field").hidden = !lyrics;
  $("filter-song-attribute").value = state.catalogue.filters.attribute;
  $("filter-song-cast").value = state.catalogue.filters.cast;
  $("filter-song-group").checked = state.catalogue.filters.groupSongs;
  $("filter-idol-label").textContent = lyrics ? "默认歌唱偶像" : "偶像";
  const meta = CATEGORY_RULES[category];
  $("catalogue-title").textContent = `${meta.icon} ${meta.name}`;
  const categoryMeta = (portal.categories || []).find((item) =>
    item.id === category
  );
  const files = Number(categoryMeta?.files || 0);
  $("catalogue-meta").textContent = [
    lyrics ? `${groupSongs(state.catalogue.bundles).length} 首歌曲 · ${index.total_bundles} 个歌词版本` : `${index.total_bundles} 个资源`,
    `共 ${formatNumber(state.catalogue.bundles.reduce(
      (sum, item) => sum + Number(item.total || 0),
      0,
    ))} 行`,
    !lyrics && files > index.total_bundles ? `切成 ${formatNumber(files)} 个数据文件` : null,
    meta.description,
  ].filter(Boolean).join(" · ");

  const idolSelect = clear($("filter-idol"));
  idolSelect.append(el("option", { value: "", text: "全部" }));
  const idols = new Map<string, Idol>();
  if (lyrics) {
    for (const idol of singerOptions(state.catalogue.bundles)) idols.set(idol.code, idol);
  } else {
    for (const bundle of state.catalogue.bundles) if (bundle.idol?.code) idols.set(bundle.idol.code, bundle.idol);
  }
  if (state.catalogue.filters.idol && !idols.has(state.catalogue.filters.idol)) state.catalogue.filters.idol = "";
  for (const idol of [...idols.values()].sort((a, b) => a.code.localeCompare(b.code))) {
    idolSelect.append(el("option", {
      value: idol.code,
      text: lyrics ? (idol.name_zh || idol.name_ja) : `${idol.name_ja}（${idol.code}）`,
      selected: state.catalogue.filters.idol === idol.code,
    }));
  }

  $("filter-status").value = state.catalogue.filters.status;
  $("filter-sort").value = state.catalogue.filters.sort;
  $("filter-keyword").value = state.catalogue.filters.keyword;
  $("filter-channel").value = state.catalogue.filters.channel;
  labelStatusOptions(presentation);

  const filtered = filterBundles(presentation, state.catalogue.filters);
  const rows = lyrics ? filterSongPresentation(filtered, state.catalogue.filters) : filtered;
  $("catalogue-results").textContent = lyrics
    ? (state.catalogue.filters.groupSongs ? `找到 ${rows.length} 首歌曲` : `找到 ${rows.length} 个歌词版本`)
    : `找到 ${rows.length} 个资源`;
  const list = clear($("bundle-list"));
  $("catalogue-empty").hidden = rows.length > 0;
  const page = paginate(rows, state.catalogue.page, PAGE_SIZE_CATALOGUE);
  state.catalogue.page = page.page;

  for (const bundle of page.rows) {
    if (lyrics) {
      list.append(renderSongCard(bundle, state.catalogue.filters.idol, true, state.catalogue.filters));
      continue;
    }
    const percent = progressPercent(bundle);
    list.append(el("button", {
      class: "bundle-row",
      type: "button",
      onclick: () => navigate("read", { file: bundle.file }),
    }, [
      el("div", { class: "bundle-main" }, [
        el("div", { class: "bundle-name", text: bundleLabel(bundle) }),
        el("div", { class: "bundle-sub" }, [
          bundle.idol ? el("span", { class: "pill idol", style: `background:${bundle.idol.color};color:${contrastInk(bundle.idol.color)}`, text: bundle.idol.name_ja }) : null,
          el("span", { text: bundle.bundle }),
          bundle.slot_based ? el("span", { text: "按槽位" }) : null,
          bundle.channel === "client" ? el("span", { text: "客户端" }) : null,
          Number(bundle.page_count) > 1 ? el("span", { class: "pill pages", text: `${bundle.page_count} 个数据页` }) : null,
        ]),
      ]),
      el("div", { class: "bundle-side" }, [
        el("div", { class: "progress-track" }, el("div", { class: "progress-fill", style: `width:${percent}%` })),
        el("div", { class: "bundle-counts", text: `${bundle.translated}/${bundle.total} 句 · ${percent}%${Number(bundle.not_needed || 0) > 0 ? `（${bundle.not_needed} 行无需翻译）` : ""}` }),
      ]),
    ]));
  }

  renderPager($("catalogue-pager"), page.page, page.totalPages, (nextPage) => {
    state.catalogue.page = nextPage;
    renderCatalogue();
  });
}

function renderPager(
  host: HTMLElement,
  page: number,
  totalPages: number,
  onGo: (page: number) => void,
): void {
  clear(host);
  if (totalPages <= 1) return;
  const add = (
    label: string,
    target: number,
    options: { disabled?: boolean; active?: boolean } = {},
  ): void => {
    host.append(el("button", {
      type: "button",
      text: label,
      disabled: options.disabled || false,
      class: options.active ? "active" : "",
      onclick: () => onGo(target),
    }));
  };
  add("‹ 上一页", page - 1, { disabled: page <= 1 });
  const start = Math.max(1, Math.min(page - 2, totalPages - 4));
  const end = Math.min(totalPages, start + 4);
  for (let index = start; index <= end; index += 1) add(String(index), index, { active: index === page });
  host.append(el("span", { class: "pager-info", text: `${page} / ${totalPages}` }));
  add("下一页 ›", page + 1, { disabled: page >= totalPages });
}

// ------------------------------------------------------------------ 对照阅读

async function findCatalogueEntry(
  relativeFile: string,
): Promise<(BundleRecord & LibraryCardEntry) | null> {
  const category = categoryOfBundleFile(relativeFile);
  if (!category) return null;
  let index: AppCategoryIndex;
  try {
    index = await loadAppCategoryIndex(category);
  } catch (_) {
    return null;
  }
  const base = bundleBaseOfFile(relativeFile);
  const wanted = String(relativeFile);
  return (index?.bundles || []).find((entry) =>
    entry.file === wanted ||
    entry.base === base ||
    (entry.pages || []).some((page) => page?.file === wanted)) || null;
}

async function resolveReadTarget(
  relativeFile: string,
  pageParam: string | number | undefined,
): Promise<ReadTarget> {
  const entry = await findCatalogueEntry(relativeFile);
  const explicit = Number.parseInt(String(pageParam ?? ""), 10);
  const wanted = Number.isFinite(explicit) && explicit > 0 ? explicit : (pageNumberOfFile(relativeFile) || 1);
  const resolved = entry ? resolveBundlePage(entry, wanted) : null;
  if (entry && resolved?.file) {
    return {
      entry,
      pages: resolved.pages,
      page: resolved.page,
      info: resolved.info,
      file: resolved.file,
      bundleFile: entry.file,
    };
  }
  return { entry: null, pages: [], page: 1, info: null, file: relativeFile, bundleFile: relativeFile };
}

function currentReadTarget(): ReadTarget {
  return {
    entry: state.read.entry,
    pages: state.read.pages,
    page: state.read.bundlePage,
    info: state.read.pageInfo,
    file: state.read.loadedFile,
    bundleFile: state.read.file,
  };
}

async function renderRead(params: RouteParams = {}): Promise<void> {
  const request = ++state.read.renderId;
  state.portal ||= asAppPortal(await loadPortal());
  const requested = params.file || state.read.urlFile || state.read.file;
  if (!requested) {
    navigate("catalogue");
    return;
  }

  const fileChanged = requested !== state.read.urlFile || !state.read.loadedFile;
  const target = (!fileChanged && params.p === undefined && state.read.pages.length)
    ? currentReadTarget()
    : await resolveReadTarget(requested, params.p !== undefined ? params.p : (fileChanged ? undefined : state.read.bundlePage));
  if (request !== state.read.renderId || state.view !== "read") return;

  if (target.file !== state.read.loadedFile) {
    const loaded = await loadAppBundle(target.file);
    if (request !== state.read.renderId || state.view !== "read") return;
    state.read.bundle = loaded;
    state.read.baseline = countLines(state.read.bundle?.lines);
    state.read.loadedFile = target.file;
    state.read.page = 1;
    state.editing = null;
  }
  state.read.file = target.bundleFile;
  state.read.urlFile = requested;
  state.read.entry = target.entry;
  state.read.pages = target.pages;
  state.read.bundlePage = target.page;
  state.read.pageInfo = target.info;

  const bundle = state.read.bundle;
  if (!bundle) return;
  renderHeader();

  $("read-title").textContent = bundleLabel(bundle);
  const pageCount = Math.max(1, (target.pages || []).length);
  $("read-meta").textContent = (bundle.category === "lyrics" ? [
    "歌曲歌词", `默认演唱：${singerSummary(target.entry || bundle)}`,
  ] : [
    categoryRule(bundle.reading_category || bundle.category)?.name,
    bundle.topic?.chapter_label,
    pageCount > 1 ? `共 ${pageCount} 页` : null,
  ]).filter(Boolean).join(" · ");

  const totals = readTotals(bundle, target.entry, state.read.baseline);
  const readCounts = clear($("read-counts"));
  readCounts.append(
    statBox(pageCount > 1 ? "整包行数" : "总行数", totals.total),
    statBox("已确认", totals.translated, "accepted"),
    statBox("待确认", totals.pending, "pending"),
    statBox("未翻译", totals.untranslated, "untranslated"),
  );
  if (totals.not_needed > 0) {
    readCounts.append(statBox("无需翻译", totals.not_needed, "not_needed"));
  }
  renderReadPageBar();
  await renderReadSongOptions(bundle, target.entry);
  if (request !== state.read.renderId || state.view !== "read") return;
  if (params.l !== undefined) { state.read.filters.keyword = ""; state.read.filters.status = ""; }

  $("read-search").value = state.read.filters.keyword;
  $("read-status").value = state.read.filters.status;
  $("read-display").value = state.read.filters.display;
  $("read-size").value = state.read.filters.size;
  $("read-highlight").checked = state.read.filters.highlight;

  const list = $("line-list");
  list.className = `line-list mode-${state.read.filters.display} size-${state.read.filters.size}`;
  clear(list);

  const keyword = state.read.filters.keyword.trim().toLowerCase();
  const rows = (bundle.lines || []).filter((line) => {
    if (state.read.filters.status && line.status !== state.read.filters.status) return false;
    if (!keyword) return true;
    return `${line.source}\n${line.translation || ""}\n${line.item_key}`.toLowerCase().includes(keyword);
  });
  $("read-empty").hidden = rows.length > 0;

  if (params.l !== undefined) {
    const focusIndex = rows.findIndex((line) => String(line.item_key) === String(params.l));
    if (focusIndex >= 0) state.read.page = Math.floor(focusIndex / PAGE_SIZE_READ) + 1;
  }

  const page = paginate(rows, state.read.page, PAGE_SIZE_READ);
  state.read.page = page.page;
  state.read.totalPages = page.totalPages;

  for (const line of page.rows) list.append(renderLine(bundle, line));
  renderPager($("read-pager"), page.page, page.totalPages, (nextPage) => {
    state.read.page = nextPage;
    renderRead();
  });

  const first = page.rows[0]?.index;
  const last = page.rows[page.rows.length - 1]?.index;
  $("read-window").textContent = rows.length
    ? `筛选后 ${formatNumber(rows.length)} 行 · 当前显示第 ${formatNumber(first)}–${formatNumber(last)} 行`
    : "筛选后没有匹配的行";
  await libraryUi.afterRead(bundle, target.entry, params);
}

async function renderReadSongOptions(
  bundle: ReadBundleView,
  entry: LibraryCardEntry | null,
): Promise<void> {
  const host = $("read-song-options");
  const select = clear($("read-song-version"));
  host.hidden = bundle.category !== "lyrics" || !bundle.song;
  if (host.hidden) return;
  const index = await loadAppCategoryIndex("lyrics");
  const current = entry || bundle;
  const group = groupSongs(index.bundles || []).find((song) => songKey(song) === songKey(current));
  const versions = group ? versionsOf(group) : [current];
  for (const [offset, version] of versions.entries()) select.append(el("option", {
    value: version.file,
    text: `${versionLabel(version, offset)} · ${singerSummary(version)}`,
    selected: version.file === state.read.file,
  }));
  select.disabled = versions.length < 2;
  const singers = current.song?.default_singers || [];
  $("read-song-singers-summary").textContent = `默认演唱：${singerSummary(current)}`;
  $("read-song-singers").textContent = singers.length
    ? singers.map((idol) => idol.name_zh || idol.name_ja).join("、") : "这首歌的演唱信息尚待补充。";
}

function renderReadPageBar(): void {
  const pages = state.read.pages || [];
  const nav = $("read-page-nav");
  const select = $("read-page-select");
  if (pages.length < 2) {
    nav.hidden = true;
    clear(select);
    $("read-page-info").textContent = "";
    return;
  }
  const page = state.read.bundlePage;
  nav.hidden = false;
  $("read-page-prev").disabled = page <= 1;
  $("read-page-next").disabled = page >= pages.length;
  clear(select);
  pages.forEach((item, offset) => {
    const number = offset + 1;
    const range = item.first_index ? `（${formatNumber(item.first_index)}–${formatNumber(item.last_index)} 行）` : "";
    select.append(el("option", { value: String(number), text: `第 ${number} 页${range}`, selected: number === page }));
  });
  $("read-page-total").textContent = `/ ${pages.length} 页`;
  const info = pages[page - 1] || {};
  const parts = [`第 ${page}/${pages.length} 页`];
  if (info.first_index) parts.push(`第 ${formatNumber(info.first_index)}–${formatNumber(info.last_index)} 行`);
  if (info.total !== undefined) parts.push(`本页 ${formatNumber(info.total)} 行`);
  $("read-page-info").textContent = parts.join(" · ");
}

function goToBundlePage(page: number | string): void {
  const total = Math.max(1, (state.read.pages || []).length);
  const wanted = Math.min(Math.max(1, Math.trunc(Number(page) || 1)), total);
  if (wanted === state.read.bundlePage) return;
  navigate("read", { file: state.read.urlFile || state.read.file, p: wanted });
}

function stepReadPage(delta: number): void {
  const nextUiPage = state.read.page + delta;
  if (nextUiPage >= 1 && nextUiPage <= (state.read.totalPages || 1)) {
    state.read.page = nextUiPage;
    renderRead().catch(showError);
    return;
  }
  const pages = state.read.pages || [];
  if (pages.length > 1) {
    const nextBundlePage = state.read.bundlePage + delta;
    if (nextBundlePage >= 1 && nextBundlePage <= pages.length) {
      goToBundlePage(nextBundlePage);
    }
  }
}

function statusLabel(status: string): string {
  if (status === "accepted") return "已确认";
  if (status === "pending") return "待确认";
  if (status === "not_needed") return "无需翻译";
  return "未翻译";
}

function canEdit(bundle: ReadBundleView | null): boolean {
  return Boolean(bundle?.edit?.path && bundle?.edit?.repo);
}

function identityLabel(
  bundle: ReadBundleView,
  line: ReadBundleLine,
): string {
  const edit: Partial<EditTarget> = bundle.edit || {};
  if (edit.kind === "manifest") return `slots[${line.manifest_index}]`;
  const field = edit.identity_field || "item_key";
  const value = line.item_key ?? line.index;
  return `${field}=${value}`;
}

function buildLineShareUrl(line: ReadBundleLine): string {
  const query = new URLSearchParams({
    file: state.read.urlFile || state.read.file,
    p: String(state.read.bundlePage || 1),
    l: String(line.item_key),
  }).toString().replace(/%2F/gi, "/");
  return `${location.origin}${location.pathname}#read?${query}`;
}

async function copyLineLink(line: ReadBundleLine): Promise<void> {
  const url = buildLineShareUrl(line);
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(url);
      toast("已复制本句直达链接", "ok");
      return;
    }
  } catch (_) { /* Fallback below when clipboard API is blocked */ }
  location.hash = url.split("#")[1];
  toast("已定位并更新地址栏链接", "ok");
}

function renderLine(
  bundle: ReadBundleView,
  line: ReadBundleLine,
): HTMLLIElement {
  const editing = Boolean(state.editing && state.editing.itemKey === line.item_key);
  const placeholder = line.status === "not_needed" ? "无需翻译（原文非日文）" : "未翻译";
  const speakerName = line.idol?.name_zh || line.idol?.name_ja || "";
  const body = el("div", { class: "line-body" }, [
    speakerName ? el("div", { class: "line-meta-row" }, [
      el("span", { class: "pill speaker-pill", text: speakerName }),
    ]) : null,
    el("div", { class: "line-source", lang: "ja" }, renderRichText(line.source, { highlight: state.read.filters.highlight })),
    el("div", {
      class: `line-translation${line.translation ? "" : " missing"}`,
    }, line.translation ? renderRichText(line.translation) : placeholder),
  ]);
  if (editing) body.append(renderEditor(bundle, line));

  return el("li", {
    class: `line-item status-${line.status}${editing ? " editing" : ""}`,
    id: `line-${encodeURIComponent(line.item_key)}`,
    "data-line-key": line.item_key,
  }, [
    el("div", { class: "line-no" }, [
      String(line.index),
      el("small", { text: line.slot_index === null || line.slot_index === undefined ? line.item_key : `槽 ${line.slot_index}` }),
    ]),
    body,
    el("div", { class: "line-actions" }, [
      el("span", { class: `badge ${line.status}`, text: statusLabel(line.status) }),
      el("div", { class: "line-action-buttons" }, [
        el("button", {
          class: "btn btn-ghost btn-sm",
          type: "button",
          title: "复制直达本句的链接",
          "aria-label": `复制第 ${line.index} 句链接`,
          onclick: () => copyLineLink(line),
        }, [svgIcon("link", { size: 13 }), el("span", { text: "链接" })]),
        el("button", {
          class: "btn btn-ghost btn-sm",
          type: "button",
          text: editing ? "取消" : "修改",
          disabled: !canEdit(bundle),
          title: canEdit(bundle) ? "用本机 Token 提交一行修改" : "该资源在上游没有可写位置",
          onclick: () => toggleEdit(line, editing),
        }),
      ]),
    ]),
  ]);
}

function toggleEdit(line: ReadBundleLine, editing: boolean): void {
  if (editing) {
    state.editing = null;
    renderRead();
    return;
  }
  if (!getToken()) {
    toast("先在「设置」里配置 GitHub Token 才能修改", "err");
    navigate("settings");
    return;
  }
  state.editing = {
    itemKey: line.item_key,
    value: line.translation || "",
    // `not_needed` 是本站判定，上游没有这个取值：开始编辑就当作"要给它加译文"，
    // 否则保存时会把一个上游不认识的状态写回去。
    status: line.status === "untranslated" || line.status === "not_needed" ? "accepted" : line.status,
  };
  renderRead();
  const input = document.querySelector(`#line-${encodeURIComponent(line.item_key)} textarea`);
  if (input instanceof HTMLTextAreaElement) {
    input.focus();
    input.setSelectionRange(input.value.length, input.value.length);
  }
}

function renderEditor(
  bundle: ReadBundleView,
  line: ReadBundleLine,
): HTMLDivElement {
  const editing = state.editing;
  if (!editing) return el("div", { class: "line-editor" });
  const textarea = el("textarea", {
    spellcheck: "false",
    placeholder: "填入中文译文…",
    oninput: (event) => {
      const target = event.currentTarget;
      if (!(target instanceof HTMLTextAreaElement)) return;
      editing.value = target.value;
      updateEditorValidation(line, target.value);
    },
  });
  textarea.value = editing.value;

  const statusSelect = el("select", { class: "input", style: "width:auto" }, [
    el("option", { value: "accepted", text: "标记为已确认", selected: editing.status !== "pending" }),
    el("option", { value: "pending", text: "标记为待确认", selected: editing.status === "pending" }),
  ]);
  statusSelect.addEventListener("change", (event) => {
    const target = event.currentTarget;
    if (target instanceof HTMLSelectElement) {
      editing.status = target.value === "pending" ? "pending" : "accepted";
    }
  });

  const aiButton = el("button", {
    class: "btn",
    type: "button",
    onclick: async () => {
      const config = getAiConfig();
      if (!config.endpoint || !config.apiKey) {
        toast("先在「设置」里配置 AI endpoint 与 key", "err");
        return;
      }
      aiButton.disabled = true;
      clear(aiButton).append(el("span", { text: "生成中…" }));
      try {
        const result = await draftTranslation({
          item: { source: line.source, bundle: bundle.bundle, category: bundle.category },
          config,
        });
        editing.value = result.text;
        textarea.value = result.text;
        updateEditorValidation(line, result.text);
      } catch (error) {
        toast(`AI 草稿失败：${errorMessage(error)}`, "err");
      } finally {
        aiButton.disabled = false;
        clear(aiButton).append(svgIcon("sparkles", { size: 14 }), el("span", { text: "AI 草稿" }));
      }
    },
  }, [svgIcon("sparkles", { size: 14 }), el("span", { text: "AI 草稿" })]);

  const wrapper = el("div", { class: "line-editor" }, [
    textarea,
    el("p", { class: "editor-validation" }),
    el("div", { class: "editor-row" }, [
      aiButton,
      statusSelect,
      el("button", { class: "btn btn-primary", type: "button", text: "提交修改", onclick: () => confirmSave(bundle, line) }),
      el("button", { class: "btn btn-ghost", type: "button", text: "取消", onclick: () => { if (state.editing === editing) state.editing = null; renderRead(); } }),
      el("span", { class: "hint tabular", text: `源文 ${line.source.length} 字 · ${identityLabel(bundle, line)}` }),
    ]),
  ]);
  queueMicrotask(() => updateEditorValidation(line, textarea.value));
  return wrapper;
}

function updateEditorValidation(line: ReadBundleLine, value: string): void {
  const host = document.querySelector(".line-item.editing .editor-validation");
  if (!host) return;
  clear(host);
  if (!value.trim()) {
    host.append(el("span", { class: "warn", text: "空译文不会写入。" }));
    return;
  }
  const result = checkTranslationFormat(line.source, value);
  if (!result.ok) {
    host.append(el("span", { class: "err", text: `格式问题：${result.errors.join("；")}` }));
    return;
  }
  host.append(el("span", { class: "ok", text: "格式检查通过" }));
  if (result.warnings.length) host.append(el("span", { class: "warn", text: ` · 提醒：${result.warnings.join("；")}` }));
}

type AppEditTarget = EditTarget & { kind: "jsonl" | "manifest" };

function editTargetFor(
  bundle: ReadBundleView,
  line: ReadBundleLine,
): AppEditTarget {
  const edit = bundle.edit;
  if (!edit) throw new Error("This bundle has no editable upstream target.");
  if (edit.kind !== "jsonl" && edit.kind !== "manifest") {
    throw new Error(`Unsupported edit target kind: ${edit.kind}`);
  }
  const path = line.edit_path || edit.path;
  return path === edit.path
    ? { ...edit, kind: edit.kind }
    : { ...edit, kind: edit.kind, path };
}

function confirmSave(
  bundle: ReadBundleView,
  line: ReadBundleLine,
): void {
  const editing = state.editing;
  if (!editing) return;
  const value = editing.value;
  if (!value.trim()) {
    toast("译文为空，未提交", "err");
    return;
  }
  const edit = editTargetFor(bundle, line);
  clear($("confirm-body")).append(
    el("p", { class: "diff-line" }, [el("strong", { text: "仓库：" }), `${edit.repo} @ ${edit.ref}`]),
    el("p", { class: "diff-line" }, [el("strong", { text: "文件：" }), edit.path]),
    el("p", { class: "diff-line" }, [el("strong", { text: "定位：" }), identityLabel(bundle, line)]),
    el("p", { class: "diff-line" }, [el("strong", { text: "状态：" }), statusLabel(editing.status)]),
    el("p", { class: "diff-line" }, [el("strong", { text: "原文：" }), line.source]),
    el("p", { class: "diff-line diff-old", text: line.translation || "（空）" }),
    el("p", { class: "diff-line diff-new", text: value }),
  );
  $("confirm-modal").hidden = false;
  $("confirm-ok").onclick = async () => {
    $("confirm-ok").disabled = true;
    try {
      const result = await commitEdit({
        token: getToken(),
        edit,
        line,
        translation: value,
        status: editing.status,
        message: `portal: 修改 ${bundle.base} ${edit.kind === "manifest" ? `slot ${line.manifest_index}` : line.item_key}`,
      });
      hideModal("confirm");
      toast(result.changed === false
        ? "内容没有变化，未提交"
        : `已提交 ${String(result.commit?.sha || "").slice(0, 8)}：页面先显示新值，等下一次重新生成数据后全站生效`, result.changed === false ? "" : "ok");
      line.translation = value;
      line.status = editing.status;
      if (state.editing === editing) state.editing = null;
      clearCache();
      await renderRead();
    } catch (error) {
      toast(`提交失败：${error instanceof WriteError ? writeErrorText(error) : errorMessage(error)}`, "err");
    } finally {
      $("confirm-ok").disabled = false;
    }
  };
}

function writeErrorText(error: WriteError): string {
  switch (error.code) {
    case "no_token": return "没有配置 Token";
    case "not_found": return "上游文件里找不到这一行（可能已被移动）";
    case "ambiguous": return "同一 item_key 匹配到多行，已拒绝写入";
    case "source_changed": return "日文源文已变化，请刷新数据后重试";
    case "conflict": return "文件刚被改过（409），请刷新数据后重试";
    case "unauthorized": return "Token 无效";
    case "forbidden": return "Token 权限不足（需要 Contents: Read and write）";
    case "unsupported_encoding": return "这个文件太大，浏览器直连改不了（没连上服务器中继）——稍后重试，或换一个较小的文件";
    default: return error.message;
  }
}

// ------------------------------------------------------------------ 图片

interface ImageNavigationChanges {
  category?: ImageCategoryId | "all";
  status?: ImageStatusFilter;
  original?: ImageOriginalFilter;
  keyword?: string;
  sort?: ImageSortId;
  page?: number;
}

function navigateImages(changes: ImageNavigationChanges = {}): void {
  const filters: ImageNavigationChanges = {
    category: state.images.category,
    status: state.images.status,
    original: state.images.original,
    keyword: $("image-search").value,
    sort: state.images.sort,
    page: 1,
    ...changes,
  };
  const params: NavigationParams = {};
  if (filters.category && filters.category !== "all") {
    params.category = filters.category;
  }
  if (filters.status && filters.status !== "all") params.status = filters.status;
  if (filters.original && filters.original !== "all") {
    params.original = filters.original;
  }
  const keyword = filters.keyword || "";
  if (keyword.trim()) params.q = keyword.trim();
  if (filters.sort && filters.sort !== "default") params.sort = filters.sort;
  if (filters.page && filters.page > 1) params.p = filters.page;
  navigate("images", params);
}

async function renderImages(params: RouteParams = {}): Promise<void> {
  const portal = state.portal ?? asAppPortal(await loadPortal());
  state.portal = portal;
  if (!state.images.data) {
    state.images.loading ||= (async () => {
      const data = await loadAppImages();
      const source = { ...assetsSource(portal), token: getToken() };
      const [reviews, submissions] = await Promise.allSettled([
        loadImageReviews(source),
        loadImageSubmissions(source),
      ]);
      if (reviews.status === "fulfilled") {
        applyImageReviews(
          (data.tasks || []).filter(isReviewImageTask),
          reviews.value,
        );
      } else {
        state.images.reviewMessage +=
          " 未能读取最新图片标记，当前显示已生成的数据；保存时会检查冲突。";
      }
      if (submissions.status === "fulfilled") {
        applyImageSubmissions(
          (data.tasks || []).filter((task): task is
            AppImageTask & ImageSubmissionUiTask => isSubmissionImageTask(task)),
          submissions.value,
          source,
        );
      } else {
        state.images.reviewMessage +=
          " 未能读取最新投稿，当前显示已生成的数据；保存时会检查冲突。";
      }
      return data;
    })();
    try { state.images.data = await state.images.loading; }
    finally { state.images.loading = null; }
  }
  if (state.view !== "images") return;
  params = parseRoute().params;
  const filters = state.images;
  filters.category =
    params.category && isImageCategory(params.category)
      ? params.category
      : "all";
  filters.status =
    params.status && isImageStatusFilter(params.status)
      ? params.status
      : "all";
  filters.original =
    params.original && isOriginalFilter(params.original)
      ? params.original
      : "all";
  filters.keyword = params.q || "";
  filters.sort =
    params.sort && isImageSort(params.sort) ? params.sort : "default";
  filters.page = Math.max(1, Number(params.p) || 1);
  const data = state.images.data;
  if (!data) return;
  const tasks = data.tasks || [];
  renderImageReviewFeedback();
  const inventoryCount = data.inventory_bundle_count || 0;
  const thumbnailCount = data.thumbnail_bundle_count || 0;
  $("images-meta").textContent = `已收录 ${formatNumber(data.texture_count ?? tasks.length)} 张图片 · 另有 ${formatNumber(inventoryCount)} 个待确认资源包`
    + (thumbnailCount ? ` · ${formatNumber(thumbnailCount)} 个缩略图资源包` : "");
  $("images-coverage-note").textContent = data.coverage?.available
    ? "待确认资源包含尚未提取或审核的图片，也可能包含无需汉化的缩略图、插画。资源包数不等于图片张数。"
      + (thumbnailCount ? "缩略图由原图自动生成，不单独翻译；原图未汉化时缩略图同样是日文。" : "")
    : "当前数据尚未提供完整图片目录，列表数量不代表全部待汉化图片。";
  const summary = clear($("image-summary"));
  const unlocalized = tasks.filter((task) => ["original_only", "pending"].includes(imageStatus(task))).length;
  for (const [id, meta] of Object.entries(IMAGE_STATUSES)) {
    const count = tasks.filter((task) => imageStatus(task) === id).length;
    summary.append(statBox(id === "original_only" ? "未汉化（含待确认）" : meta.name, id === "original_only" ? unlocalized : count, meta.badge));
    const statusOption = $("image-status").querySelector<HTMLOptionElement>(
      `option[value="${id}"]`,
    );
    if (statusOption) {
      statusOption.textContent =
        `${id === "original_only" ? "已收录未汉化" : meta.name}（${formatNumber(count)}）`;
    }
  }
  const unlocalizedOption = $("image-status").querySelector<HTMLOptionElement>(
    'option[value="unlocalized"]',
  );
  if (unlocalizedOption) {
    unlocalizedOption.textContent =
      `未汉化（含待确认） · ${formatNumber(unlocalized)}`;
  }
  const submittedOption = $("image-status").querySelector<HTMLOptionElement>(
    'option[value="submitted"]',
  );
  if (submittedOption) {
    submittedOption.textContent =
      `已提交汉化（待审核） · ${formatNumber(
        tasks.filter((task) => task.submission).length,
      )}`;
  }
  $("image-status").value = filters.status;
  $("image-original").value = filters.original;
  $("image-search").value = filters.keyword;
  $("image-sort").value = filters.sort;

  const tabs = clear($("image-category-tabs"));
  const categories: Array<{
    id: ImageCategoryId | "all";
    name: string;
    icon: string;
    count: number;
  }> = [{
    id: "all",
    name: "全部",
    icon: "",
    count: data.categories?.all ?? data.total ?? tasks.length,
  }, ...IMAGE_CATEGORY_ORDER.map((id) => ({
    id,
    name: IMAGE_CATEGORY_RULES[id].name,
    icon: IMAGE_CATEGORY_RULES[id].icon,
    count: data.categories?.[id] || 0,
  }))];
  for (const category of categories) {
    tabs.append(el("button", {
      class: `domain-tab${state.images.category === category.id ? " active" : ""}`,
      type: "button",
      text: `${category.name}（${category.count}）`,
      "aria-pressed": state.images.category === category.id ? "true" : "false",
      onclick: () => navigateImages({ category: category.id }),
    }));
  }

  const rows = filterImageTasks(tasks, filters);
  state.images.filteredRows = rows;

  imageObserver?.disconnect();
  imageObserver = typeof IntersectionObserver === "function"
    ? new IntersectionObserver((entries, observer) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        const target = entry.target;
        observer.unobserve(target);
        imageThumbLoaders.get(target)?.();
      }
    }, { rootMargin: "320px 0px" })
    : null;

  const grid = clear($("image-grid"));
  $("image-empty").hidden = rows.length > 0;
  const page = paginate(rows, state.images.page, PAGE_SIZE_CATALOGUE);
  state.images.page = page.page;
  $("image-results").textContent = `找到 ${formatNumber(rows.length)} 条记录${rows.length ? ` · 第 ${page.page} / ${page.totalPages} 页` : ""}`;

  for (const task of page.rows) grid.append(renderImageCard(task));
  renderPager($("image-pager"), page.page, page.totalPages, (nextPage) => {
    navigateImages({ page: nextPage });
  });
}

function imageMissingText(
  task: AppImageTask,
  side: ImageTaskSide,
): string {
  if (imageSrc(task, side) && !imageDisplayReady(task, side)) return "完整图尚未拼接";
  if (side === "original") {
    if (typeof task.original_issue === "string") return task.original_issue;
    if (task.kind === "bundle_thumbnail") return "缩略图由原图生成，尚未提取";
    return task.kind === "bundle_inventory" ? "尚未提取原图" : "原图尚未发布";
  }
  const status = imageStatus(task);
  if (status === "localized") return "汉化图片暂不可用";
  if (status === "not_needed") return "无需汉化";
  if (status === "derived") return "缩略图随原图汉化，暂不可查看";
  if (status === "pending") return "待确认汉化需求或审核结果";
  return "尚未汉化";
}

function renderImagePreview(
  task: AppImageTask,
  side: ImageTaskSide,
): HTMLButtonElement {
  const thumb = el("div", { class: "image-thumb" });
  const label = side === "original" ? "日文原图" : !task.localized_url && task.submission ? "汉化投稿（待审核）" : "汉化图片";
  if (imageDisplayReady(task, side)) {
    const canvas = el("canvas", { role: "img", "aria-label": `${task.task_id} ${label}完整图`, hidden: true });
    const loading = el("span", { class: "thumb-missing", text: "准备加载预览…" });
    thumb.append(canvas, loading);
    let started = false;
    const startLoad = () => {
      if (started) return;
      started = true;
      loading.textContent = "正在拼接完整图…";
      loadDisplayImage(canvas, task, side).then(() => {
        if (!thumb.isConnected) return;
        canvas.hidden = false;
        loading.remove();
      }).catch(() => {
        canvas.remove();
        loading.textContent = `${label}完整图加载失败`;
      });
    };
    if (imageObserver) {
      imageThumbLoaders.set(thumb, startLoad);
      imageObserver.observe(thumb);
    } else {
      startLoad();
    }
  } else {
    thumb.append(el("span", { class: "thumb-missing", text: imageMissingText(task, side) }));
  }
  return el("button", { class: `image-preview${task.height > task.width * 1.5 ? " image-preview-portrait" : ""}`, type: "button", "aria-label": `查看 ${task.task_id} ${label}`, onclick: () => openLightbox(task) }, [
    el("span", { class: "image-preview-label", text: label }), thumb,
  ]);
}

function imageRowLabel(task: AppImageTask): string {
  if (task.kind === "bundle_thumbnail") return "缩略图 · 随原图自动生成，不单独翻译";
  if (task.kind === "bundle_inventory") return "资源包 · 图片张数待确认";
  return task.width && task.height ? `${task.width}×${task.height}` : "尺寸待确认";
}

function renderImageCard(task: AppImageTask): HTMLElement {
  const status = IMAGE_STATUSES[imageStatus(task)];
  const bundleRow = task.kind.startsWith("bundle_");
  return el("article", { class: "image-card" }, [
    el("div", { class: "image-body" }, [
      el("div", {
        class: "image-id",
        text: bundleRow ? task.bundle ?? "" : task.task_id,
      }),
      el("div", { class: "image-sub" }, [
        el("span", {
          class: `badge ${status.badge}`,
          text: status.name,
        }),
        el("span", { class: "tabular", text: imageRowLabel(task) }),
        el("span", { text: task.category_name || task.category }),
        task.submission ? el("span", { class: "badge pending", text: "汉化投稿待审核" }) : null,
      ]),
      task.thumbnail_parent ? el("div", { class: "image-sub" }, [el("span", { text: `对应原图：${task.thumbnail_parent}` })]) : null,
      el("button", { class: "btn btn-ghost", type: "button", text: "放大对照", onclick: () => openLightbox(task) }),
      imageReviewButton(task),
      isSubmissionImageTask(task) ? imageSubmissionUi.button(task) : null,
    ]),
    renderImagePreview(task, "original"),
    renderImagePreview(task, "localized"),
  ]);
}

function imageReviewButton(task: AppImageTask): HTMLButtonElement | null {
  if (task.submission) return null;
  if (task.has_localized || task.kind.startsWith("bundle_") || !imageDisplayReady(task, "original")) return null;
  if (imageStatus(task) === "not_needed" && !task.review_decision) return null;
  if (!isReviewImageTask(task)) return null;
  const marked = imageStatus(task) === "not_needed";
  return el("button", {
    class: "btn btn-ghost image-review-button", type: "button", disabled: state.images.reviewBusy,
    text: marked ? "撤销无需汉化" : "无需汉化",
    onclick: () => saveImageReview(task, marked ? null : {
      status: "not_needed", source_sha256: task.original_sha256, revision: crypto.randomUUID(),
    }),
  });
}

function renderImageReviewFeedback(): void {
  const feedback = clear($("image-review-feedback"));
  feedback.hidden = !state.images.reviewMessage;
  if (feedback.hidden) return;
  feedback.append(el("span", { text: state.images.reviewMessage }));
  const undo = state.images.reviewUndo;
  if (undo) feedback.append(" ", el("button", {
    class: "btn btn-ghost", type: "button", text: "撤销上次操作", disabled: state.images.reviewBusy,
    onclick: () => saveImageReview(undo.task, undo.previous, undo.decision, true),
  }));
}

async function saveImageReview(
  task: ImageReviewTask & AppImageTask,
  decision: ImageReviewDecision | null,
  expected: ImageReviewDecision | null = task.review_decision || null,
  undoing = false,
): Promise<void> {
  if (state.images.reviewBusy) return;
  if (!getToken()) {
    toast("先在「设置」里配置有资源仓库写入权限的 GitHub Token 才能标记", "err");
    return;
  }
  state.images.reviewBusy = true;
  document.querySelectorAll<HTMLButtonElement>(".image-review-button").forEach(
    (button) => { button.disabled = true; },
  );
  state.images.reviewMessage = "正在保存图片标记…";
  renderImageReviewFeedback();
  try {
    const portal = state.portal;
    const data = state.images.data;
    if (!portal || !data) throw new Error("图片数据尚未载入。");
    const result = await commitImageReview({
      ...assetsSource(portal),
      token: getToken(),
      task,
      expected,
      decision,
    });
    applyImageReviews(
      (data.tasks || []).filter(isReviewImageTask),
      result.document,
    );
    state.images.reviewUndo = undoing ? null : { task,
      previous: result.previous?.source_sha256 === task.original_sha256 ? result.previous : null, decision };
    const commitSha = typeof result.commit.sha === "string"
      ? result.commit.sha
      : "";
    state.images.reviewMessage =
      `${decision ? "已标记为无需汉化" : "已撤销无需汉化标记"}：${task.task_id}（已保存 ${commitSha.slice(0, 8)}）`;
    toast(decision ? "标记成功，可撤销；已从未汉化列表移出" : "已撤销，图片恢复原来的状态", "ok");
  } catch (error) {
    state.images.reviewMessage = error instanceof WriteError
      ? `保存失败：${error.code === "conflict"
        ? "图片标记已变化，请在设置中重新拉取数据后重试"
        : writeErrorText(error)}`
      : `保存失败：${errorMessage(error)}`;
    toast(state.images.reviewMessage, "err");
  } finally {
    state.images.reviewBusy = false;
    if (state.view === "images") await renderImages(parseRoute().params);
    else renderImageReviewFeedback();
    const activeTask = state.lightbox?.task;
    if (activeTask) {
      const reviewActions = [
        imageReviewButton(activeTask),
        isSubmissionImageTask(activeTask)
          ? imageSubmissionUi.button(activeTask)
          : null,
      ].filter((node): node is HTMLButtonElement => node !== null);
      clear($("lightbox-review-actions")).append(...reviewActions);
      $("lightbox-image-missing").textContent = imageMissingText(activeTask, "localized");
      const imageStatusNode = $("lightbox-meta").querySelector<HTMLElement>(
        "[data-image-status]",
      );
      if (imageStatusNode) {
        imageStatusNode.textContent =
          `状态：${IMAGE_STATUSES[imageStatus(activeTask)].name}`;
      }
    }
  }
}

function setLightboxMode(mode: LightboxMode): void {
  if (!state.lightbox) return;
  state.lightbox.mode = mode;
  $("lightbox-figure-original").hidden = mode === "localized";
  $("lightbox-figure-localized").hidden = mode === "original";
  $("lightbox-mode-compare").classList.toggle("active", mode === "compare");
  $("lightbox-mode-original").classList.toggle("active", mode === "original");
  $("lightbox-mode-localized").classList.toggle("active", mode === "localized");
}

function lightboxTaskIndex(): number {
  const task = state.lightbox?.task;
  const rows = state.images.filteredRows || [];
  if (!task || !rows.length) return -1;
  return rows.findIndex((row) => row.task_id === task.task_id);
}

function stepLightbox(delta: number): void {
  const rows = state.images.filteredRows || [];
  const index = lightboxTaskIndex();
  if (index < 0) return;
  const next = rows[index + delta];
  if (next) openLightbox(next, { preserveTrigger: true, mode: state.lightbox?.mode || "compare" });
}

function openLightbox(
  task: AppImageTask,
  {
    preserveTrigger = false,
    mode = "compare",
  }: { preserveTrigger?: boolean; mode?: LightboxMode } = {},
): void {
  if (!preserveTrigger) lastLightboxTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  for (const url of state.lightbox?.downloads || []) URL.revokeObjectURL(url);
  state.lightbox = { task, downloads: [], mode };
  $("lightbox").hidden = false;
  setLightboxMode(mode);
  renderLightbox();
  $("lightbox-mode-compare").focus();
}

function closeLightbox(): void {
  for (const url of state.lightbox?.downloads || []) URL.revokeObjectURL(url);
  const hadLightbox = Boolean(state.lightbox);
  state.lightbox = null;
  hideModal("lightbox");
  if (hadLightbox && lastLightboxTrigger && lastLightboxTrigger.isConnected) {
    lastLightboxTrigger.focus();
  }
  if (hadLightbox) lastLightboxTrigger = null;
}

function renderLightbox(): void {
  const current = state.lightbox;
  if (!current) return;
  const { task } = current;
  $("lightbox").classList.toggle("lightbox-portrait", task.height > task.width * 1.5);
  const body = $("lightbox").querySelector<HTMLElement>(".lightbox-body");
  if (body) body.scrollTop = 0;
  const reference = originalReference(task);

  $("lightbox-title").textContent = task.kind.startsWith("bundle_")
    ? task.bundle ?? ""
    : task.task_id;
  const caption = $("lightbox-figure-localized").querySelector<HTMLElement>(
    "figcaption",
  );
  if (caption) {
    caption.textContent =
      !task.localized_url && task.submission ? "汉化投稿（待审核）" : "汉化图片";
  }
  $("lightbox-download").textContent = !task.localized_url && task.submission ? "下载投稿图" : "下载汉化图";
  lightboxImage("lightbox-original", "lightbox-original-missing", task, "original", "lightbox-download-original");
  lightboxImage("lightbox-image", "lightbox-image-missing", task, "localized", "lightbox-download");

  const index = lightboxTaskIndex();
  const rows = state.images.filteredRows || [];
  $("lightbox-prev").disabled = index <= 0;
  $("lightbox-next").disabled = index < 0 || index >= rows.length - 1;

  const meta = clear($("lightbox-meta"));
  meta.append(
    el("span", { class: "tabular", text: task.width && task.height ? `${formatNumber(task.width)}×${formatNumber(task.height)}` : "尺寸待确认" }),
    el("span", { text: `资源：${task.bundle}` }),
    el("span", { text: `分类：${task.category_name || task.category}` }),
    el("span", { "data-image-status": true, text: `状态：${IMAGE_STATUSES[imageStatus(task)].name}` }),
  );
  if (task.thumbnail_parent) meta.append(el("span", { text: `对应原图：${task.thumbnail_parent}` }));
  const reviewActions = [
    imageReviewButton(task),
    isSubmissionImageTask(task) ? imageSubmissionUi.button(task) : null,
  ].filter((node): node is HTMLButtonElement => node !== null);
  clear($("lightbox-review-actions")).append(...reviewActions);
  if (reference && !reference.published) {
    meta.append(el("span", { class: "warn", text: "原图尚未发布" }));
    meta.append(el("span", { class: "hint", text: `原图 sha256：${reference.sha || "（未提供）"}` }));
    if (reference.path) meta.append(el("span", { class: "hint", text: `原图路径：${reference.path}` }));
  }
}

async function lightboxImage(
  canvasId: "lightbox-original" | "lightbox-image",
  missingId: "lightbox-original-missing" | "lightbox-image-missing",
  task: AppImageTask,
  side: "original" | "localized",
  downloadId: "lightbox-download-original" | "lightbox-download",
): Promise<void> {
  const canvas = $(canvasId);
  const missing = $(missingId);
  const download = $(downloadId);
  const current = state.lightbox;
  if (!current) return;
  canvas.hidden = true;
  missing.hidden = false;
  download.hidden = true;
  download.removeAttribute("href");
  if (!imageDisplayReady(task, side)) {
    missing.textContent = imageMissingText(task, side);
    return;
  }
  missing.textContent = "正在拼接完整图…";
  try {
    const rendered = document.createElement("canvas");
    await loadDisplayImage(rendered, task, side);
    if (state.lightbox !== current) return;
    canvas.width = rendered.width;
    canvas.height = rendered.height;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("无法创建图片画布");
    context.drawImage(rendered, 0, 0);
    canvas.hidden = false;
    missing.hidden = true;
    const blob = await displayImageBlob(rendered);
    if (state.lightbox !== current) return;
    const url = URL.createObjectURL(blob);
    current.downloads.push(url);
    download.href = url;
    download.setAttribute("download", `${String(task.task_id).replace(/[^\w.-]+/g, "_")}-${side}-complete.png`);
    download.hidden = false;
  } catch (_) {
    if (state.lightbox !== current) return;
    missing.hidden = false;
    missing.textContent = "完整图加载或导出失败，请稍后重试";
  }
}

// ------------------------------------------------------------------ 设置

function renderTokenEntry(assetsRepo: string): void {
  const description = encodeURIComponent("MLTD 翻译查阅站（单行提交）");
  $("pat-create-fine").href = "https://github.com/settings/personal-access-tokens/new";
  $("pat-create-classic").href = `https://github.com/settings/tokens/new?scopes=public_repo&description=${description}`;
  $("pat-guide-repo").textContent = assetsRepo || "kohakunamori/MLTDTranslationAssets";
}

async function renderSettings(): Promise<void> {
  const portal = state.portal ?? asAppPortal(await loadPortal());
  state.portal = portal;
  renderHeader();

  $("pat-input").value = getToken();
  renderTokenEntry(portal.sources?.assets?.repo || "");
  const ai = getAiConfig();
  $("ai-endpoint").value = ai.endpoint || "";
  $("ai-key").value = ai.apiKey || "";
  $("ai-model").value = ai.model || "";

  const sources = clear($("settings-sources"));
  const rows = [
    ["数据生成时间", portal.generated_at || "未知"],
    ["资源仓库", `${portal.sources?.assets?.repo || "—"} @ ${portal.sources?.assets?.ref || "—"}`],
    ["资源 commit", portal.sources?.assets?.commit || "（未提供）"],
    ["客户端仓库", `${portal.sources?.client?.repo || "—"} @ ${portal.sources?.client?.ref || "—"}`],
    ["客户端 commit", portal.sources?.client?.commit || "（未提供）"],
    ["Assets 版本", portal.releases?.assets?.asset_version || "—"],
    ["Client 版本", portal.releases?.client?.client_version || "—"],
    ["数据文件数（含分页）", formatNumber(portal.totals?.files || 0)],
    ["图片基址", portal.image_base || "—"],
    ["数据入口", dataUrl("portal.json")],
  ];
  for (const [key, value] of rows) sources.append(el("dt", { text: key }), el("dd", { text: value }));

  updatePatStatus(getToken() ? "已保存 Token（未验证）" : "未配置 Token：整站只读", "");
}

function updatePatStatus(text: string, kind: string): void {
  const node = $("pat-status");
  node.textContent = text;
  node.className = `settings-status ${kind}`.trim();
}

// ------------------------------------------------------------------ 键盘焦点与快捷方式

function viewSearchInput(): HTMLInputElement | null {
  switch (state.view) {
    case "overview": return $("song-search");
    case "catalogue": return $("filter-keyword");
    case "read": return $("read-search");
    case "idols": return $("idols-query");
    case "topics": return $("topics-query");
    case "search": return $("search-query");
    case "images": return $("image-search");
    default: return null;
  }
}

function trapLightboxFocus(event: KeyboardEvent): void {
  const panel = $("lightbox")?.querySelector(".modal-panel");
  if (!panel) return;
  const focusables = [
    ...panel.querySelectorAll<HTMLElement>(
      'a[href]:not([hidden]), button:not(:disabled):not([hidden]), input:not(:disabled), select:not(:disabled), [tabindex]:not([tabindex="-1"])',
    ),
  ].filter((node) => node.offsetParent !== null);
  if (!focusables.length) return;
  const first = focusables[0];
  const last = focusables[focusables.length - 1];
  if (!first || !last) return;
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first.focus();
  }
}

// ------------------------------------------------------------------ 事件绑定

function debounce<Arguments extends unknown[]>(
  fn: (...args: Arguments) => void,
  wait: number,
): (...args: Arguments) => void {
  let timer: ReturnType<typeof setTimeout> | null = null;
  return (...args: Arguments): void => {
    if (timer !== null) {
      clearTimeout(timer);
      pendingDebounceTimers.delete(timer);
    }
    const next = setTimeout(() => {
      pendingDebounceTimers.delete(next);
      timer = null;
      fn(...args);
    }, wait);
    timer = next;
    pendingDebounceTimers.add(next);
  };
}

const pendingDebounceTimers = new Set<ReturnType<typeof setTimeout>>();

function bindEvents(): () => void {
  const cleanups: Array<() => void> = [];
  const listen = <Target extends EventTarget>(
    target: Target,
    type: string,
    listener: EventListener,
    options?: boolean | AddEventListenerOptions,
  ): void => {
    target.addEventListener(type, listener, options);
    cleanups.push(() => target.removeEventListener(type, listener, options));
  };

  imageSubmissionUi.bind();
  cleanups.push(() => {
    const current = document.getElementById("image-submit-form");
    if (current instanceof HTMLFormElement) {
      // The submission controller exposes a reusable bind hook but no unbind
      // hook. Replacing its form removes both delegated listeners while
      // preserving the stable IDs and nested markup for a later remount.
      current.replaceWith(current.cloneNode(true));
    }
  });
  cleanups.push(libraryUi.bindEvents());
  listen($("theme-toggle"), "click", () => cycleTheme());
  listen($("nav-menu-toggle"), "click", () => {
    const expanded =
      $("nav-menu-toggle").getAttribute("aria-expanded") === "true";
    setMobileNavOpen(!expanded);
  });
  const colorScheme = window.matchMedia?.(
    "(prefers-color-scheme: dark)",
  );
  if (colorScheme) {
    listen(colorScheme, "change", () => {
      if (getThemePreference() === "system") applyThemePreference("system");
    });
  }
  listen(window, "storage", (event) => {
    if (event instanceof StorageEvent && event.key === THEME_STORAGE_KEY) {
      applyThemePreference(getThemePreference());
    }
  });

  listen($("lightbox-mode-compare"), "click", () =>
    setLightboxMode("compare"));
  listen($("lightbox-mode-original"), "click", () =>
    setLightboxMode("original"));
  listen($("lightbox-mode-localized"), "click", () =>
    setLightboxMode("localized"));
  listen($("lightbox-prev"), "click", () => stepLightbox(-1));
  listen($("lightbox-next"), "click", () => stepLightbox(1));

  listen($("logo-home"), "click", (event) => {
    event.preventDefault();
    navigate("overview");
  });
  for (const form of [$("pat-form"), $("ai-form")]) {
    listen(form, "submit", (event) => event.preventDefault());
  }
  for (const button of document.querySelectorAll<HTMLElement>("[data-nav]")) {
    listen(button, "click", () => {
      if (button.dataset.nav) navigate(button.dataset.nav);
    });
  }
  for (const node of document.querySelectorAll<HTMLElement>("[data-close]")) {
    listen(node, "click", () => {
      const closeTarget = node.dataset.close;
      if (closeTarget === "image-submit") imageSubmissionUi.close();
      else if (closeTarget === "lightbox") closeLightbox();
      else if (closeTarget) hideModal(closeTarget);
    });
  }

  listen($("hero-random-song"), "click", async () => {
    const index = await loadAppCategoryIndex("lyrics");
    const songs = groupSongs(index.bundles || []);
    if (!songs.length) return;
    const selected = songs[Math.floor(Math.random() * songs.length)];
    if (!selected) return;
    const primary = primaryVersion(selected);
    if (primary?.file) navigate("read", { file: primary.file });
  });
  listen($("hero-untranslated"), "click", () => {
    state.catalogue.filters.status = "untranslated";
    state.catalogue.filters.sort = "progress-asc";
    state.catalogue.page = 1;
    navigate("catalogue", {
      category: "lyrics",
      status: "untranslated",
      sort: "progress-asc",
    });
  });
  listen($("btn-reload-data"), "click", () => {
    void reloadData();
  });
  listen($("settings-reload"), "click", () => {
    void reloadData();
  });

  const refreshSongSearch = debounce(() => {
    void renderSongGrid();
  }, 150);
  listen($("song-search"), "input", () => {
    state.songKeyword = $("song-search").value;
    state.songPage = 1;
    refreshSongSearch();
  });
  listen($("song-idol"), "change", () => {
    state.songIdol = $("song-idol").value;
    state.songPage = 1;
    void renderSongGrid();
  });
  listen($("song-group"), "change", () => {
    state.songGrouped = $("song-group").checked;
    state.songPage = 1;
    void renderSongGrid();
  });
  listen($("song-attribute"), "change", () => {
    state.songAttribute = $("song-attribute").value;
    state.songPage = 1;
    void renderSongGrid();
  });
  listen($("song-cast"), "change", () => {
    const value = $("song-cast").value;
    state.songCast = value === "solo" ||
        value === "unit" ||
        value === "all" ||
        value === "unknown"
      ? value
      : "";
    state.songPage = 1;
    void renderSongGrid();
  });
  listen($("filter-song-attribute"), "change", () => {
    state.catalogue.filters.attribute = $("filter-song-attribute").value;
    state.catalogue.page = 1;
    void renderCatalogue();
  });
  listen($("filter-song-cast"), "change", () => {
    const value = $("filter-song-cast").value;
    state.catalogue.filters.cast = value === "solo" ||
        value === "unit" ||
        value === "all" ||
        value === "unknown"
      ? value
      : "";
    state.catalogue.page = 1;
    void renderCatalogue();
  });
  listen($("filter-song-group"), "change", () => {
    state.catalogue.filters.groupSongs = $("filter-song-group").checked;
    state.catalogue.page = 1;
    void renderCatalogue();
  });
  listen($("read-song-version"), "change", () => {
    const file = $("read-song-version").value;
    if (file) navigate("read", { file });
  });

  listen($("catalogue-back"), "click", () => navigate("overview"));
  listen($("read-back"), "click", () =>
    navigate("catalogue", {
      category: state.read.bundle?.category || "lyrics",
    }));

  listen($("filter-category"), "change", () => {
    state.catalogue.page = 1;
    state.catalogue.filters.idol = "";
    navigate("catalogue", { category: $("filter-category").value });
  });
  listen($("filter-idol"), "change", () => {
    state.catalogue.filters.idol = $("filter-idol").value;
    state.catalogue.page = 1;
    void renderCatalogue();
  });
  listen($("filter-status"), "change", () => {
    state.catalogue.filters.status = $("filter-status").value;
    state.catalogue.page = 1;
    void renderCatalogue();
  });
  listen($("filter-channel"), "change", () => {
    state.catalogue.filters.channel = $("filter-channel").value;
    state.catalogue.page = 1;
    void renderCatalogue();
  });
  listen($("filter-sort"), "change", () => {
    const value = $("filter-sort").value;
    if (isBundleSort(value)) state.catalogue.filters.sort = value;
    void renderCatalogue();
  });
  const refreshCatalogueSearch = debounce(() => {
    void renderCatalogue();
  }, 150);
  listen($("filter-keyword"), "input", () => {
    state.catalogue.filters.keyword = $("filter-keyword").value;
    state.catalogue.page = 1;
    refreshCatalogueSearch();
  });

  listen($("read-search"), "input", debounce(() => {
    state.read.filters.keyword = $("read-search").value;
    state.read.page = 1;
    void renderRead();
  }, 150));
  listen($("read-page-prev"), "click", () =>
    goToBundlePage(state.read.bundlePage - 1));
  listen($("read-page-next"), "click", () =>
    goToBundlePage(state.read.bundlePage + 1));
  listen($("read-page-select"), "change", () =>
    goToBundlePage($("read-page-select").value));
  listen($("read-status"), "change", () => {
    state.read.filters.status = $("read-status").value;
    state.read.page = 1;
    void renderRead();
  });
  listen($("read-display"), "change", () => {
    state.read.filters.display = $("read-display").value;
    void renderRead();
  });
  listen($("read-size"), "change", () => {
    state.read.filters.size = $("read-size").value;
    void renderRead();
  });
  listen($("read-highlight"), "change", () => {
    state.read.filters.highlight = $("read-highlight").checked;
    void renderRead();
  });

  listen($("image-sort"), "change", () => {
    const value = $("image-sort").value;
    if (isImageSort(value)) navigateImages({ sort: value });
  });
  listen($("image-status"), "change", () => {
    const value = $("image-status").value;
    if (isImageStatusFilter(value)) navigateImages({ status: value });
  });
  listen($("image-original"), "change", () => {
    const value = $("image-original").value;
    if (isOriginalFilter(value)) navigateImages({ original: value });
  });
  listen($("image-reset"), "click", () =>
    navigateImages({
      category: "all",
      status: "all",
      original: "all",
      keyword: "",
      sort: "default",
    }));
  listen($("image-search"), "input", debounce(() => {
    if (state.view === "images") {
      navigateImages({ keyword: $("image-search").value });
    }
  }, 150));

  listen($("pat-save"), "click", () => {
    const value = $("pat-input").value.trim();
    setToken(value);
    state.writeStatus = null;
    updatePatStatus(
      value ? "已保存到本机 localStorage" : "已清除 Token：整站只读",
      value ? "ok" : "",
    );
    renderHeader();
    toast(value ? "Token 已保存在本机" : "Token 已清除", "ok");
  });
  listen($("pat-toggle-vis"), "click", () => {
    const input = $("pat-input");
    const hidden = input.type === "password";
    input.type = hidden ? "text" : "password";
    $("pat-toggle-vis").textContent = hidden ? "隐藏" : "显示";
  });
  listen($("pat-clear"), "click", () => {
    setToken("");
    $("pat-input").value = "";
    state.writeStatus = null;
    updatePatStatus("已清除 Token：整站只读", "");
    renderHeader();
  });
  listen($("pat-verify"), "click", async () => {
    const token = $("pat-input").value.trim() || getToken();
    if (!token) {
      updatePatStatus("没有可验证的 Token", "err");
      return;
    }
    updatePatStatus("验证中…", "");
    try {
      const repo = state.portal?.sources?.assets?.repo || "";
      const status = await verifyToken({ token, repo });
      state.writeStatus = status;
      if (status.canPush) {
        updatePatStatus(
          `✓ 已登录 @${status.login}：对 ${repo} 有写权限，可以直接在阅读页改了` +
            `${status.scopes?.length
              ? `（scopes: ${status.scopes.join(", ")}）`
              : "（细粒度 token）"}`,
          "ok",
        );
      } else {
        const why = status.repo?.visible === false
          ? `这个 Token 看不到 ${repo}（经典 Token 需要 public_repo，细粒度 Token 需要在 Repository access 里选中它）`
          : `这个 Token 对 ${repo} 只有 ${
              status.repo?.permission === "read" ? "读" : "受限"
            }权限，需要在 Permissions 里把 Contents 设为 Read and write`;
        updatePatStatus(
          `✗ 已登录 @${status.login}，但还不能写入：${why}。细粒度 Token 改完保存即可（值不变），经典 Token 需要重新生成。`,
          "err",
        );
      }
      renderHeader();
    } catch (error) {
      updatePatStatus(`验证失败：${errorMessage(error)}`, "err");
    }
  });

  listen($("ai-save"), "click", () => {
    setAiConfig({
      endpoint: $("ai-endpoint").value,
      apiKey: $("ai-key").value,
      model: $("ai-model").value,
    });
    $("ai-status").textContent = "已保存在本机 localStorage";
    $("ai-status").className = "settings-status ok";
  });
  listen($("ai-clear"), "click", () => {
    setAiConfig({ endpoint: "", apiKey: "", model: "" });
    $("ai-endpoint").value = "";
    $("ai-key").value = "";
    $("ai-model").value = "";
    $("ai-status").textContent = "已清除 AI 配置";
    $("ai-status").className = "settings-status";
  });
  listen($("ai-test"), "click", async () => {
    const config = {
      endpoint: $("ai-endpoint").value,
      apiKey: $("ai-key").value,
      model: $("ai-model").value,
    };
    $("ai-status").textContent = "测试中…";
    $("ai-status").className = "settings-status";
    try {
      const result = await testAiConnection({ config });
      $("ai-status").textContent =
        `连接成功（model: ${result.model || config.model || "未知"}）`;
      $("ai-status").className = "settings-status ok";
    } catch (error) {
      $("ai-status").textContent = `连接失败：${errorMessage(error)}`;
      $("ai-status").className = "settings-status err";
    }
  });

  let slashGuard: {
    target: HTMLInputElement;
    prevValue: string;
    expiresAt: number;
  } | null = null;

  listen(document, "pointerdown", () => {
    slashGuard = null;
  }, true);
  listen(document, "beforeinput", (event) => {
    if (!slashGuard || !(event instanceof InputEvent)) return;
    if (
      performance.now() <= slashGuard.expiresAt &&
      event.target === slashGuard.target &&
      event.data === "/"
    ) {
      event.preventDefault();
      slashGuard = null;
    }
  }, true);
  listen(document, "input", (event) => {
    if (!slashGuard || !(event instanceof InputEvent)) return;
    const guard = slashGuard;
    slashGuard = null;
    if (
      performance.now() <= guard.expiresAt &&
      event.target === guard.target &&
      (event.data === "/" || guard.target.value === `${guard.prevValue}/`)
    ) {
      guard.target.value = guard.prevValue;
      event.stopImmediatePropagation();
    }
  }, true);
  listen(document, "keyup", (event) => {
    if (!(event instanceof KeyboardEvent)) return;
    if (slashGuard && (event.key === "/" || event.code === "Slash")) {
      slashGuard = null;
    }
  }, true);
  listen(document, "keydown", (event) => {
    if (!(event instanceof KeyboardEvent)) return;
    const lightboxOpen = !$("lightbox").hidden;
    const modalOpen = lightboxOpen ||
      !$("image-submit-modal").hidden ||
      !$("confirm-modal").hidden;

    if (event.key === "Escape") {
      slashGuard = null;
      if (!$("image-submit-modal").hidden) {
        imageSubmissionUi.close();
        return;
      }
      if (!$("confirm-modal").hidden) {
        hideModal("confirm");
        return;
      }
      if (lightboxOpen) {
        closeLightbox();
        return;
      }
      setMobileNavOpen(false);
      return;
    }

    if (lightboxOpen) {
      if (event.key === "Tab") {
        trapLightboxFocus(event);
        return;
      }
      if (event.key === "ArrowLeft") {
        event.preventDefault();
        stepLightbox(-1);
        return;
      }
      if (event.key === "ArrowRight") {
        event.preventDefault();
        stepLightbox(1);
        return;
      }
      return;
    }

    if (modalOpen || event.ctrlKey || event.metaKey || event.altKey) return;
    const active = document.activeElement;
    if (
      active instanceof HTMLElement &&
      (active.matches("input, textarea, select") || active.isContentEditable)
    ) {
      slashGuard = null;
      return;
    }

    if (event.key === "/") {
      const target = viewSearchInput();
      if (target) {
        event.preventDefault();
        event.stopPropagation();
        slashGuard = {
          target,
          prevValue: target.value,
          expiresAt: performance.now() + 250,
        };
        target.focus();
        target.scrollIntoView({ block: "center" });
      }
      return;
    }

    slashGuard = null;
    if (state.view === "read") {
      if (event.key === "[") {
        event.preventDefault();
        stepReadPage(-1);
      } else if (event.key === "]") {
        event.preventDefault();
        stepReadPage(1);
      }
    }
  }, true);

  listen(window, "hashchange", () => {
    void applyRoute().catch(showError);
  });

  return () => {
    imageObserver?.disconnect();
    imageObserver = null;
    for (const timer of pendingDebounceTimers) clearTimeout(timer);
    pendingDebounceTimers.clear();
    for (const cleanup of cleanups.splice(0)) cleanup();
  };
}

function showFatal(message: string): void {
  $("fatal-detail").textContent = message;
  $("fatal").hidden = false;
  $("main").hidden = true;
}

function showError(error: unknown): void {
  if (error instanceof DataError) {
    showFatal(error.message);
    return;
  }
  console.error(error);
  toast(`出错了：${errorMessage(error)}`, "err");
}

async function reloadData() {
  if (state.images.reviewBusy) {
    toast("图片标记正在保存，请完成后再重新拉取数据", "err");
    return;
  }
  clearCache();
  imageSubmissionUi.close();
  state.images.data = null;
  state.images.filteredRows = [];
  state.images.reviewUndo = null;
  state.images.reviewMessage = "";
  state.read.bundle = null;
  state.read.loadedFile = "";
  state.read.pages = [];
  state.read.entry = null;
  try {
    await applyRoute();
    toast("数据已重新拉取", "ok");
  } catch (error) {
    showError(error);
  }
}

let portalRun = 0;
let portalStartup: Promise<void> | null = null;
let portalCleanup: (() => void) | null = null;
let installedTestHooks: PortalTestHooks | null = null;
let previousTestHooks: PortalTestHooks | undefined;
let hadPreviousTestHooks = false;

function installTestHooks(): void {
  if (typeof window === "undefined") return;
  hadPreviousTestHooks = Object.hasOwn(window, "__portalTestHooks");
  previousTestHooks = window.__portalTestHooks;
  const hooks: PortalTestHooks = {
    state,
    applyRoute,
    loadPortal,
    loadCategoryIndex,
    loadBundle,
    loadImages,
    renderRichText,
    filterBundles,
    percentOf,
    progressPercent,
    bundleLabel,
    checkTranslationFormat,
    canEdit,
    navigate,
    resolveReadTarget,
    resolveBundlePage,
    categoryOfBundleFile,
    bundleBaseOfFile,
    pageNumberOfFile,
    countLines,
    readTotals,
    identityLabel,
    editTargetFor,
    imageSrc,
    filterImageTasks,
    originalReference,
    goToBundlePage,
  };
  installedTestHooks = hooks;
  window.__portalTestHooks = hooks;
}

function removeTestHooks(): void {
  if (
    typeof window === "undefined" ||
    installedTestHooks === null ||
    window.__portalTestHooks !== installedTestHooks
  ) {
    return;
  }
  if (hadPreviousTestHooks) {
    window.__portalTestHooks = previousTestHooks;
  } else {
    delete window.__portalTestHooks;
  }
  installedTestHooks = null;
  previousTestHooks = undefined;
  hadPreviousTestHooks = false;
}

function assertPortalShellMounted(): void {
  const root = document.getElementById("portal-root");
  const main = document.getElementById("main");
  if (!root || !main || !root.contains(main)) {
    throw new Error("Portal shell is not mounted; call startPortal after the Preact shell exists.");
  }
}

async function init(run: number): Promise<void> {
  applyThemePreference(getThemePreference());
  const cleanup = bindEvents();
  if (run !== portalRun) {
    cleanup();
    return;
  }
  portalCleanup = cleanup;
  installTestHooks();
  let portal: PortalData;
  try {
    portal = await loadPortal();
  } catch (error) {
    if (run === portalRun) showFatal(errorMessage(error));
    return;
  }
  if (run !== portalRun) return;
  state.portal = asAppPortal(portal);
  renderHeader();
  try {
    await applyRoute();
  } catch (error) {
    if (run === portalRun) showError(error);
  }
}

export function startPortal(): Promise<void> {
  if (portalStartup) return portalStartup;
  if (portalCleanup) return Promise.resolve();
  assertPortalShellMounted();
  const run = ++portalRun;
  const startup = init(run);
  portalStartup = startup;
  void startup.then(
    () => {
      if (portalStartup === startup) portalStartup = null;
    },
    () => {
      if (portalStartup === startup) portalStartup = null;
    },
  );
  return startup;
}

export function stopPortal(): void {
  portalRun++;
  imageSubmissionUi.dispose();
  portalStartup = null;
  const cleanup = portalCleanup;
  portalCleanup = null;
  cleanup?.();
  libraryUi.beforeRoute("");
  imageObserver?.disconnect();
  imageObserver = null;
  for (const timer of pendingDebounceTimers) clearTimeout(timer);
  pendingDebounceTimers.clear();
  clearToastTimer();
  state.songRenderId++;
  state.read.renderId++;
  const downloads = state.lightbox?.downloads || [];
  for (const url of downloads) URL.revokeObjectURL(url);
  state.lightbox = null;
  lastLightboxTrigger = null;
  for (const id of ["confirm-modal", "lightbox", "image-submit-modal"]) {
    const modal = document.getElementById(id);
    if (modal) modal.hidden = true;
  }
  removeTestHooks();
}
