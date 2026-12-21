import { isRecord } from "../types.ts";

const STORAGE_KEY = "mltd.portal.library.v1";
const MAX_FAVORITES = 500;
const MAX_RECENT = 100;
const MAX_POSITIONS = 250;

export interface Bookmark {
  id: string;
  file: string;
  label: string;
  category: string;
  updated_at: number;
}

export interface ReadingPosition {
  file: string;
  p: number;
  line: string;
  updated_at: number;
}

export interface PersonalData {
  version: 1;
  favorites: Bookmark[];
  recent: Bookmark[];
  positions: Record<string, ReadingPosition>;
}

export interface PersonalEntryInput {
  channel?: string;
  category?: string;
  bundle?: string;
  file?: string;
}

export interface BookmarkInput {
  id?: string;
  file?: string;
  label?: string;
  category?: string;
  updated_at?: number;
}

export interface PositionInput {
  file?: string;
  p?: number | string;
  line?: string | number | null;
  updated_at?: number;
}

export interface PersonalStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export interface PersonalStore {
  reload(): PersonalData;
  readonly available: boolean;
  snapshot(): PersonalData;
  isFavorite(id: string): boolean;
  position(id: string): ReadingPosition | null;
  toggleFavorite(value: BookmarkInput): boolean;
  visit(value: BookmarkInput): boolean;
  savePosition(id: string, value: PositionInput): boolean;
  removeFavorite(id: string): boolean;
  clearRecent(): boolean;
  exportData(): string;
  importData(text: string): boolean;
}

function emptyPersonalData(): PersonalData {
  return { version: 1, favorites: [], recent: [], positions: {} };
}

function validFile(value: unknown): value is string {
  return (
    typeof value === "string" &&
    /^bundles\/[a-z_]+\/[a-zA-Z0-9_.-]+\.json$/.test(value)
  );
}

function boundedString(value: unknown, limit: number): string {
  return typeof value === "string" ? value.slice(0, limit) : "";
}

function finiteNumber(value: unknown): value is number {
  return typeof value === "number" && Number.isFinite(value);
}

export function itemId(entry: PersonalEntryInput): string {
  return `${entry.channel || "assets"}:${entry.category || ""}:${entry.bundle || entry.file}`;
}

export function cleanBookmark(value: unknown): Bookmark | null {
  if (!isRecord(value) || !validFile(value.file)) return null;
  return {
    id: boundedString(value.id, 250) || value.file,
    file: value.file,
    label: boundedString(value.label, 200) || "阅读内容",
    category: boundedString(value.category, 50),
    updated_at: finiteNumber(value.updated_at) ? value.updated_at : 0,
  };
}

export function cleanPosition(value: unknown): ReadingPosition | null {
  if (!isRecord(value) || !validFile(value.file)) return null;
  return {
    file: value.file,
    p: Math.max(
      1,
      Math.min(10_000, Math.trunc(Number(value.p) || 1)),
    ),
    line: boundedString(String(value.line ?? ""), 250),
    updated_at: finiteNumber(value.updated_at) ? value.updated_at : 0,
  };
}

function uniqueBookmarks(values: unknown, limit: number): Bookmark[] {
  const cleaned = (Array.isArray(values) ? values : [])
    .map(cleanBookmark)
    .filter((bookmark): bookmark is Bookmark => bookmark !== null);
  return [...new Map(cleaned.map((bookmark) => [bookmark.id, bookmark])).values()]
    .slice(0, limit);
}

export function cleanPersonalData(doc: unknown): PersonalData {
  if (!isRecord(doc) || doc.version !== 1) return emptyPersonalData();

  const rawPositions = isRecord(doc.positions) ? doc.positions : {};
  const positions = Object.entries(rawPositions)
    .map(([id, position]) => {
      const cleaned = cleanPosition(position);
      return [id.slice(0, 250), cleaned] as const;
    })
    .filter(
      (entry): entry is readonly [string, ReadingPosition] =>
        entry[1] !== null,
    )
    .sort((left, right) => right[1].updated_at - left[1].updated_at)
    .slice(0, MAX_POSITIONS);

  return {
    version: 1,
    favorites: uniqueBookmarks(doc.favorites, MAX_FAVORITES),
    recent: uniqueBookmarks(doc.recent, MAX_RECENT),
    positions: Object.fromEntries(positions),
  };
}

export function createPersonalStore(
  storage: PersonalStorage | null | undefined,
  { now = () => Date.now() }: { now?: () => number } = {},
): PersonalStore {
  let data = emptyPersonalData();
  let available = Boolean(storage);

  const save = (): boolean => {
    data = cleanPersonalData(data);
    try {
      if (!storage) throw new Error("Storage unavailable");
      storage.setItem(STORAGE_KEY, JSON.stringify(data));
      available = true;
    } catch {
      available = false;
    }
    return available;
  };

  const reload = (): PersonalData => {
    try {
      const parsed: unknown = JSON.parse(storage?.getItem(STORAGE_KEY) || "null");
      data = cleanPersonalData(parsed);
    } catch {
      available = false;
    }
    return data;
  };
  reload();

  return {
    reload,
    get available() {
      return available;
    },
    snapshot: () => structuredClone(data),
    isFavorite: (id) => data.favorites.some((bookmark) => bookmark.id === id),
    position: (id) => data.positions[id] || null,
    toggleFavorite(value) {
      const item = cleanBookmark({ ...value, updated_at: now() });
      if (!item) return false;
      if (data.favorites.some((bookmark) => bookmark.id === item.id)) {
        data.favorites = data.favorites.filter(
          (bookmark) => bookmark.id !== item.id,
        );
      } else {
        data.favorites = [item, ...data.favorites].slice(0, MAX_FAVORITES);
      }
      return save();
    },
    visit(value) {
      const item = cleanBookmark({ ...value, updated_at: now() });
      if (!item) return false;
      data.recent = [
        item,
        ...data.recent.filter((bookmark) => bookmark.id !== item.id),
      ].slice(0, MAX_RECENT);
      return save();
    },
    savePosition(id, value) {
      const position = cleanPosition({ ...value, updated_at: now() });
      if (!position) return false;
      data.positions[id] = position;
      return save();
    },
    removeFavorite(id) {
      data.favorites = data.favorites.filter(
        (bookmark) => bookmark.id !== id,
      );
      return save();
    },
    clearRecent() {
      data.recent = [];
      data.positions = {};
      return save();
    },
    exportData: () => JSON.stringify(data, null, 2),
    importData(text) {
      const parsed: unknown = JSON.parse(text);
      if (
        !isRecord(parsed) ||
        parsed.version !== 1 ||
        !Array.isArray(parsed.favorites)
      ) {
        throw new Error("无法识别这份收藏备份。");
      }
      const incoming = cleanPersonalData(parsed);
      data = cleanPersonalData({
        version: 1,
        favorites: [...data.favorites, ...incoming.favorites],
        recent: [...data.recent, ...incoming.recent],
        positions: { ...data.positions, ...incoming.positions },
      });
      return save();
    },
  };
}

export function browserPersonalStore(): PersonalStore {
  let storage: PersonalStorage | undefined;
  try {
    storage = globalThis.localStorage;
  } catch {
    // Use memory when persistence is blocked.
  }
  return createPersonalStore(storage);
}
