import type {
  BundleLine,
  Counts,
  EditTarget,
  Idol,
  JsonRecord,
  JsonValue,
  Song,
} from "../types.ts";
import { isRecord } from "../types.ts";

export const DATA_ROOT = "data/";

export interface PortalData {
  generated_at?: string;
  totals?: PortalTotals;
  categories?: CategorySummary[];
  domains?: DomainSummary[];
  image_statuses?: ImageStatusSummary;
}

export interface PortalTotals extends Partial<Counts> {
  bundles?: number;
  files?: number;
  progress_percent?: number;
}

export interface CategorySummary {
  id?: string;
  name?: string;
  total?: number;
  translated?: number;
  pending?: number;
  untranslated?: number;
  not_needed?: number;
  bundles?: number;
}

export interface DomainSummary {
  id?: string;
  name?: string;
  total?: number;
}

export interface ImageStatusSummary {
  all?: number;
  localized?: number;
  original_only?: number;
  pending?: number;
  derived?: number;
  not_needed?: number;
}

export interface BundlePage extends BundlePageEntry {
  file: string;
  page: number | null;
  total: number;
}

export interface BundleRecord extends Partial<Counts> {
  bundle?: string;
  file?: string;
  base?: string;
  category?: string;
  channel?: string;
  repo_path?: string;
  idol?: Idol;
  title?: { name_ja?: string; name_zh?: string };
  song?: Song;
  versions?: BundleRecord[];
  pages?: BundlePage[];
  page_count?: number;
}

export interface CategoryIndex {
  category?: string;
  total_bundles?: number;
  bundles?: BundleRecord[];
}

export interface BundleData extends BundleRecord {
  category?: string;
  lines?: BundleLine[];
  edit?: EditTarget;
  page?: number | null;
  first_index?: number;
  last_index?: number;
  total_lines?: number;
}

export interface ImageTask {
  task_id?: string;
  category?: string;
  has_localized?: boolean;
  localized_path?: string | null;
  localized_url?: string | null;
  submission_url?: string | null;
  original_url?: string | null;
  original_path?: string | null;
  original_sha256?: string | null;
  original_published?: boolean;
}

export interface ImageIndex {
  total?: number;
  categories?: Record<string, number>;
  statuses?: ImageStatusSummary;
  tasks?: ImageTask[];
}

export interface LibraryIndex {
  idols?: JsonRecord[];
  topics?: JsonRecord[];
}

export type LibraryFile = JsonRecord;

export interface DataFetchOptions {
  fetchImpl?: typeof fetch;
  force?: boolean;
}

export class DataError extends Error {
  readonly code: string;
  readonly detail: JsonValue | null;

  constructor(
    code: string,
    message: string,
    detail: JsonValue | null = null,
  ) {
    super(message);
    this.name = "DataError";
    this.code = code;
    this.detail = detail;
  }
}

const jsonCache = new Map<string, Promise<unknown>>();

function fetchImplOf(options: DataFetchOptions): typeof fetch | undefined {
  return options.fetchImpl || globalThis.fetch;
}

export function dataUrl(relativePath: string): string {
  return `${DATA_ROOT}${String(relativePath).replace(/^\/+/, "")}`;
}

async function fetchJson(
  url: string,
  { cacheMode = "no-cache" }: { cacheMode?: RequestCache } = {},
  options: DataFetchOptions = {},
): Promise<unknown> {
  const fetchImpl = fetchImplOf(options);
  if (typeof fetchImpl !== "function") {
    throw new DataError("no_fetch", "当前环境没有 fetch");
  }
  let response: Response;
  try {
    response = await fetchImpl(url, {
      cache: cacheMode,
      headers: { accept: "application/json" },
    });
  } catch (error) {
    throw new DataError(
      "network_error",
      `无法读取 ${url}：${error instanceof Error ? error.message : String(error)}`,
      { url },
    );
  }
  if (!response.ok) {
    throw new DataError(
      "http_error",
      `无法读取 ${url}（HTTP ${response.status}）`,
      { url, status: response.status },
    );
  }
  try {
    return await response.json();
  } catch {
    throw new DataError("invalid_json", `${url} 不是合法 JSON`, { url });
  }
}

function objectData(value: unknown, url: string): JsonRecord {
  if (!isRecord(value)) {
    throw new DataError("invalid_json", `${url} 不是合法 JSON`, { url });
  }
  const output: JsonRecord = {};
  for (const [key, item] of Object.entries(value)) {
    if (!isJsonValue(item)) {
      throw new DataError("invalid_json", `${url} 不是合法 JSON`, { url });
    }
    output[key] = item;
  }
  return output;
}

function isJsonValue(value: unknown): value is JsonValue {
  if (
    value === null ||
    typeof value === "string" ||
    typeof value === "number" ||
    typeof value === "boolean"
  ) {
    return true;
  }
  if (Array.isArray(value)) return value.every(isJsonValue);
  return isRecord(value) && Object.values(value).every(isJsonValue);
}

async function cached(
  url: string,
  cacheMode: RequestCache,
  options: DataFetchOptions,
): Promise<JsonRecord> {
  if (!options.force && jsonCache.has(url)) {
    const cachedValue = await jsonCache.get(url);
    return objectData(cachedValue, url);
  }
  const pending = fetchJson(url, { cacheMode }, options);
  jsonCache.set(url, pending);
  try {
    const value = await pending;
    const object = objectData(value, url);
    jsonCache.set(url, Promise.resolve(object));
    return object;
  } catch (error) {
    jsonCache.delete(url);
    throw error;
  }
}

// `portal.json`: site metadata and counts. Reloaded because it determines the
// active data version.
export function loadPortal(options: DataFetchOptions = {}): Promise<PortalData> {
  return cached(dataUrl("portal.json"), "no-store", options);
}

export function loadCategoryIndex(
  category: string,
  options: DataFetchOptions = {},
): Promise<CategoryIndex> {
  return cached(
    dataUrl(`catalogue/${encodeURIComponent(category)}.json`),
    "no-store",
    options,
  );
}

export function loadBundle(
  relativeFile: string,
  options: DataFetchOptions = {},
): Promise<BundleData> {
  return cached(dataUrl(relativeFile), "default", options);
}

export function loadImages(options: DataFetchOptions = {}): Promise<ImageIndex> {
  return cached(dataUrl("images.json"), "no-store", options);
}

export function loadLibrary(
  options: DataFetchOptions = {},
): Promise<LibraryIndex> {
  return cached(dataUrl("library/index.json"), "no-store", options);
}

export function loadLibraryFile(
  file: string,
  options: DataFetchOptions = {},
): Promise<LibraryFile> {
  if (!/^library\/(?:idols|topics)\/[a-zA-Z0-9_-]+\.json$/.test(file)) {
    throw new DataError("invalid_path", "无法识别此内容。");
  }
  return cached(dataUrl(file), "no-cache", options);
}

export function clearCache(): void {
  jsonCache.clear();
}

export function categoryOfBundleFile(relativeFile: string): string {
  const match = /^bundles\/([^/]+)\//.exec(
    String(relativeFile || "").replace(/^\/+/, ""),
  );
  return match?.[1] || "";
}

export function bundleBaseOfFile(relativeFile: string): string {
  const name = String(relativeFile || "").split("/").pop() || "";
  return name.replace(/\.json$/i, "").replace(/\.p\d+$/i, "");
}

export function pageNumberOfFile(relativeFile: string): number | null {
  const match = /\.p(\d+)\.json$/i.exec(String(relativeFile || ""));
  return match?.[1] ? Number(match[1]) : null;
}

export interface BundlePageEntry {
  file?: string;
  page?: number | null;
  total?: number;
  pages?: readonly BundlePageEntry[];
}

export function bundlePages(entry: BundlePageEntry | null | undefined): BundlePage[] {
  const pages = Array.isArray(entry?.pages)
    ? entry.pages
        .filter(
          (page): page is BundlePageEntry & { file: string } =>
            Boolean(page && page.file),
        )
        .map((page) => ({
          ...page,
          file: page.file,
          page: page.page ?? null,
          total: Number(page.total || 0),
        }))
    : [];
  if (pages.length) return pages;
  return entry?.file
    ? [{ file: entry.file, page: null, total: Number(entry.total || 0) }]
    : [];
}

export interface ResolvedBundlePage {
  pages: BundlePage[];
  page: number;
  info: BundlePage | null;
  file: string | null;
}

export function resolveBundlePage(
  entry: BundlePageEntry | null | undefined,
  requestedPage = 1,
): ResolvedBundlePage {
  const pages = bundlePages(entry);
  const wanted = Math.trunc(Number(requestedPage));
  const page = pages.length
    ? Math.min(
        Math.max(1, Number.isFinite(wanted) ? wanted : 1),
        pages.length,
      )
    : 1;
  const info = pages[page - 1] || null;
  return { pages, page, info, file: info?.file || entry?.file || null };
}

export function imageSrc(
  task: ImageTask | null | undefined,
  side = "localized",
): string | null {
  if (!task) return null;
  if (side === "original") return task.original_url || null;
  if (side === "submission") return task.submission_url || null;
  return task.localized_url || task.submission_url || null;
}

export interface OriginalReference {
  path: string | null;
  sha: string | null;
  published: boolean;
}

export function originalReference(
  task: ImageTask | null | undefined,
): OriginalReference | null {
  const path = task?.original_path || null;
  const sha = task?.original_sha256 || null;
  if (!path && !sha) return null;
  return { path, sha, published: Boolean(task?.original_published) };
}

export type BundleSort =
  | "default"
  | "progress-asc"
  | "progress-desc"
  | "size-desc"
  | "name";

export interface BundleFilters {
  idol?: string;
  status?: string;
  channel?: string;
  keyword?: string;
  sort?: BundleSort;
}

export function filterBundles<T extends BundleRecord>(
  bundles: readonly T[],
  {
    idol = "",
    status = "",
    channel = "",
    keyword = "",
    sort = "default",
  }: BundleFilters = {},
): T[] {
  const needle = String(keyword).trim().toLowerCase();
  let rows = bundles.filter((bundle) => {
    if (channel && (bundle.channel || "assets") !== channel) return false;
    if (
      idol &&
      (bundle.song
        ? !bundle.song.default_singers?.some((singer) => singer.code === idol)
        : bundle.idol?.code !== idol)
    ) {
      return false;
    }
    if (status === "untranslated" && Number(bundle.untranslated || 0) === 0) {
      return false;
    }
    if (status === "pending" && Number(bundle.pending || 0) === 0) return false;
    if (
      status === "complete" &&
      (Number(bundle.untranslated || 0) > 0 ||
        Number(bundle.pending || 0) > 0)
    ) {
      return false;
    }
    if (needle) {
      const searchable = bundle.versions || [bundle];
      const haystack = searchable
        .map((entry) =>
          [
            entry.bundle,
            entry.base,
            entry.song?.name_ja || "",
            entry.song?.name_zh || "",
            entry.repo_path || "",
            (entry.song?.default_singers || [])
              .map(
                (singer) =>
                  `${singer.name_ja} ${singer.name_zh} ${singer.code}`,
              )
              .join(" "),
          ].join("\n"),
        )
        .join("\n")
        .toLowerCase();
      if (!haystack.includes(needle)) return false;
    }
    return true;
  });

  if (sort === "progress-asc" || sort === "progress-desc") {
    const ratio = (bundle: T): number => {
      const total = Number(bundle.total || 0);
      return total > 0 ? Number(bundle.translated || 0) / total : 1;
    };
    rows = rows
      .slice()
      .sort((left, right) =>
        sort === "progress-asc"
          ? ratio(left) - ratio(right)
          : ratio(right) - ratio(left),
      );
  } else if (sort === "size-desc") {
    rows = rows
      .slice()
      .sort((left, right) => Number(right.total || 0) - Number(left.total || 0));
  } else if (sort === "name") {
    rows = rows
      .slice()
      .sort((left, right) =>
        bundleLabel(left).localeCompare(bundleLabel(right), "ja"),
      );
  }
  return rows;
}

export function bundleLabel(bundle: BundleRecord | null | undefined): string {
  if (!bundle) return "—";
  if (bundle.category === "lyrics" && !bundle.song?.name_ja) {
    return `曲名待确认（${bundle.base || bundle.bundle || "未知资源"}）`;
  }
  if (bundle.title?.name_zh || bundle.title?.name_ja) {
    return bundle.title.name_zh || bundle.title.name_ja || "";
  }
  const name = bundle.song?.name_ja || bundle.base || bundle.bundle || "";
  return bundle.song?.name_zh && bundle.song.name_zh !== bundle.song.name_ja
    ? `${name} / ${bundle.song.name_zh}`
    : name;
}

export function progressPercent(record: Partial<Counts> | null | undefined): number {
  const total =
    Number(record?.total || 0) - Number(record?.not_needed || 0);
  const translated = Number(record?.translated || 0);
  if (!(total > 0)) return 0;
  return Math.round((translated / total) * 1000) / 10;
}

export function percentOf(translated: number, total: number): number {
  if (!total) return 0;
  return Math.round((translated / total) * 1000) / 10;
}
