export const BLOOM_BYTES = 32768;

export interface SearchFilters {
  keyword?: string;
  idol?: string;
  status?: string;
  categories?: readonly string[];
}

export type SearchSource = string;
export type SearchCategory = string;
export type SearchLabel = string;
export type SearchPlaceholder = number | string;
export type SearchRow = readonly [
  number,
  number | string,
  string,
  string,
  string,
  string | null | undefined,
  string?,
];
export type SearchFileDefinition = readonly [
  SearchSource,
  SearchCategory,
  SearchLabel,
  SearchPlaceholder,
  readonly string[] | undefined,
];

export interface SearchShardDocument {
  rows: unknown[];
  files: unknown[];
}

export interface SearchResult {
  file: string;
  category: string;
  label: string;
  p: SearchPlaceholder;
  index: number | string;
  line: string;
  status: string | null | undefined;
  source: string;
  translation: string;
}

export interface SearchProgress {
  total: number;
  results: SearchResult[];
  scanned: number;
  shards: number;
}

export interface SearchCorpusResult {
  total: number;
  results: SearchResult[];
  scanned: number;
  shards?: number;
}

export interface SearchShard {
  file: string;
  category?: string;
  bloom?: string;
}

export interface SearchManifest {
  shards?: readonly SearchShard[];
}

export interface SearchCorpusOptions {
  manifest: unknown;
  fetchShard: (file: string, signal?: AbortSignal) => Promise<unknown>;
  filters?: SearchFilters;
  signal?: AbortSignal;
  onProgress?: (progress: SearchProgress) => void;
  limit?: number;
}

export function normalizeSearch(
  text: string | null | undefined,
): string {
  return String(text || "")
    .replace(/<\/?(?:b|color(?:=[^>]+)?)>/gi, "")
    .normalize("NFKC")
    .toLowerCase()
    .replace(/\s+/g, " ")
    .trim();
}

function tokens(text: string): string[] {
  const chars = Array.from(normalizeSearch(text));
  const values = chars.map((character) => `c:${character}`);
  for (let index = 1; index < chars.length; index += 1) {
    values.push(`b:${chars[index - 1]}${chars[index]}`);
  }
  return values;
}

function hashes(token: string): readonly [number, number] {
  let first = 2166136261;
  let second = 5381;
  for (let index = 0; index < token.length; index += 1) {
    const code = token.charCodeAt(index);
    first = Math.imul(first ^ code, 16777619);
    second = Math.imul(second, 33) ^ code;
  }
  return [first >>> 0, second >>> 0];
}

export function buildBloom(texts: readonly string[]): Uint8Array {
  const bits = new Uint8Array(BLOOM_BYTES);
  for (const text of texts) {
    for (const token of new Set(tokens(text))) {
      for (const hash of hashes(token)) {
        const bit = hash % (BLOOM_BYTES * 8);
        const byteIndex = bit >> 3;
        bits[byteIndex] = (bits[byteIndex] ?? 0) | (1 << (bit & 7));
      }
    }
  }
  return bits;
}

export function bloomMayMatch(
  encoded: string | null | undefined,
  keyword: string | null | undefined,
): boolean {
  // Missing filters degrade to a full scan; they must never omit matching rows.
  if (!encoded || !keyword) return true;
  let bits: Uint8Array;
  try {
    const binary = globalThis.atob(encoded);
    bits = Uint8Array.from(binary, (character) => character.charCodeAt(0));
  } catch {
    return true;
  }
  if (bits.length !== BLOOM_BYTES) return true;
  return tokens(keyword).every((token) =>
    hashes(token).every((hash) => {
      const bit = hash % (BLOOM_BYTES * 8);
      return ((bits[bit >> 3] ?? 0) & (1 << (bit & 7))) !== 0;
    }),
  );
}

export function rowMatches(
  row: SearchRow,
  definition: SearchFileDefinition,
  { keyword = "", idol = "", status = "" }: SearchFilters = {},
): boolean {
  const needle = normalizeSearch(keyword);
  return (
    (!idol || definition[4]?.includes(idol) || row[6] === idol) &&
    (!status || row[5] === status) &&
    (normalizeSearch(row[3]).includes(needle) ||
      normalizeSearch(row[4]).includes(needle))
  );
}

export function excerpt(
  text: string | null | undefined,
  keyword: string | null | undefined,
  limit = 160,
): string {
  const raw = String(text || "").replace(/\s+/g, " ");
  const normalizedKeyword = normalizeSearch(keyword);
  const at = normalizeSearch(raw).indexOf(normalizedKeyword);
  const start = Math.max(0, at - Math.floor(limit / 3));
  return (
    (start ? "…" : "") +
    raw.slice(start, start + limit) +
    (raw.length > start + limit ? "…" : "")
  );
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function parseManifest(value: unknown): SearchManifest | null {
  if (!isRecord(value) || !Array.isArray(value.shards)) return null;
  const shards: SearchShard[] = [];
  for (const raw of value.shards) {
    if (!isRecord(raw) || typeof raw.file !== "string") continue;
    const shard: SearchShard = { file: raw.file };
    if (typeof raw.category === "string") shard.category = raw.category;
    if (typeof raw.bloom === "string") shard.bloom = raw.bloom;
    shards.push(shard);
  }
  return { shards };
}

function parseRow(value: unknown): SearchRow | null {
  if (!Array.isArray(value) || value.length < 5) return null;
  const [
    fileIndex,
    index,
    line,
    source,
    translation,
    status,
    idol,
  ] = value;
  if (
    typeof fileIndex !== "number" ||
    (typeof index !== "number" && typeof index !== "string") ||
    typeof line !== "string" ||
    typeof source !== "string" ||
    typeof translation !== "string" ||
    (typeof status !== "string" && status !== null && status !== undefined) ||
    (typeof idol !== "string" && idol !== undefined)
  ) {
    return null;
  }
  return [fileIndex, index, line, source, translation, status, idol];
}

function parseDefinition(value: unknown): SearchFileDefinition | null {
  if (!Array.isArray(value) || value.length < 4) return null;
  const [file, category, label, placeholder, idolCodes] = value;
  if (
    typeof file !== "string" ||
    typeof category !== "string" ||
    typeof label !== "string" ||
    (typeof placeholder !== "number" && typeof placeholder !== "string")
  ) {
    return null;
  }
  const codes = Array.isArray(idolCodes)
    ? idolCodes.filter((code): code is string => typeof code === "string")
    : undefined;
  return [file, category, label, placeholder, codes];
}

function parseShardDocument(value: unknown): SearchShardDocument {
  if (!isRecord(value) || !Array.isArray(value.rows) || !Array.isArray(value.files)) {
    throw new Error("搜索资料不完整，请刷新后重试。");
  }
  return { rows: value.rows, files: value.files };
}

export async function searchCorpus({
  manifest,
  fetchShard,
  filters = {},
  signal,
  onProgress = () => {},
  limit = 200,
}: SearchCorpusOptions): Promise<SearchCorpusResult> {
  const keyword = normalizeSearch(filters.keyword);
  if (!keyword) return { total: 0, results: [], scanned: 0 };
  const parsedManifest = parseManifest(manifest);
  const selected = (parsedManifest?.shards || []).filter(
    (shard) =>
      (!filters.categories?.length ||
        filters.categories.includes(shard.category || "")) &&
      bloomMayMatch(shard.bloom, keyword),
  );
  const results: SearchResult[] = [];
  let total = 0;
  let scanned = 0;
  for (const shard of selected) {
    signal?.throwIfAborted();
    const document = parseShardDocument(await fetchShard(shard.file, signal));
    const definitions = document.files.map(parseDefinition);
    for (const rawRow of document.rows) {
      const row = parseRow(rawRow);
      if (!row) continue;
      const definition = definitions[row[0]];
      if (!definition || !rowMatches(row, definition, { ...filters, keyword })) {
        continue;
      }
      total += 1;
      if (results.length < limit) {
        results.push({
          file: definition[0],
          category: definition[1],
          label: definition[2],
          p: definition[3],
          index: row[1],
          line: row[2],
          status: row[5],
          source: excerpt(row[3], keyword),
          translation: excerpt(row[4], keyword),
        });
      }
    }
    scanned += 1;
    onProgress({
      total,
      results: results.slice(),
      scanned,
      shards: selected.length,
    });
  }
  return { total, results, scanned, shards: selected.length };
}
