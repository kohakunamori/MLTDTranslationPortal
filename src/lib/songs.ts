import type { Idol, Song } from "../types.ts";

export interface SongCounts {
  total?: number;
  translated?: number;
  untranslated?: number;
  pending?: number;
  not_needed?: number;
}

export interface SongEntry extends SongCounts {
  file?: string;
  bundle?: string;
  base?: string;
  channel?: string;
  category?: string;
  song?: Song | undefined;
  versions?: SongEntry[];
}

export interface SongGroup<T extends SongEntry = SongEntry> extends SongCounts {
  group_key: string;
  versions: T[];
  song?: Song | undefined;
}

export type GroupedSong<T extends SongEntry> = T & SongGroup<T>;

// Shared song presentation rules. Each lyric version keeps its own reading link.
export function songKey(entry: SongEntry): string {
  const channel = entry.channel || "assets";
  const id = Number(entry.song?.mst_song_id);
  if (id > 0) return `${channel}:song:${id}`;
  const canonical = entry.song?.canonical_key || entry.song?.variant_of;
  return canonical
    ? `${channel}:song:${canonical}`
    : `${channel}:file:${entry.file || entry.bundle || entry.base}`;
}

export function versionsOf(entry: SongEntry): SongEntry[] {
  return entry.versions || [entry];
}

export function primaryVersion(
  entry: SongEntry,
  idol = "",
): SongEntry | undefined {
  const versions = versionsOf(entry);
  const matching = idol
    ? versions.filter((version) =>
        version.song?.default_singers?.some((singer) => singer.code === idol),
      )
    : [];
  return (matching.length ? matching : versions)[0];
}

export function groupSongs<T extends SongEntry>(
  bundles: readonly T[],
): GroupedSong<T>[] {
  const groups = new Map<string, T[]>();
  for (const entry of bundles) {
    const key = songKey(entry);
    const existing = groups.get(key);
    if (existing) existing.push(entry);
    else groups.set(key, [entry]);
  }

  const grouped: GroupedSong<T>[] = [];
  for (const [key, entries] of groups.entries()) {
    const versions = entries.slice().sort(
      (left, right) =>
        Number(Boolean(left.song?.variant_of)) -
          Number(Boolean(right.song?.variant_of)) ||
        String(left.bundle).localeCompare(String(right.bundle), "en"),
    );
    const primary = versions[0];
    if (!primary) continue;

    const singers = new Map<string, Idol>();
    for (const version of versions) {
      for (const singer of version.song?.default_singers || []) {
        singers.set(singer.code, singer);
      }
    }
    const song = primary.song
      ? {
          ...primary.song,
          default_singers: [...singers.values()],
        }
      : undefined;
    const sum = (field: keyof SongCounts): number =>
      versions.reduce(
        (total, version) => total + Number(version[field] || 0),
        0,
      );
    grouped.push({
      ...primary,
      group_key: key,
      versions,
      song,
      total: sum("total"),
      translated: sum("translated"),
      untranslated: sum("untranslated"),
      pending: sum("pending"),
      not_needed: sum("not_needed"),
    });
  }
  return grouped;
}

export function versionLabel(entry: SongEntry, index = 0): string {
  return entry.song?.variant_of ? `其他版本 ${index || 1}` : "主要版本";
}

export function singerSummary(entry: Pick<SongEntry, "song">): string {
  const singers = entry.song?.default_singers || [];
  if (!singers.length) return "演唱信息待补充";
  if (
    singers.length >= 52 &&
    Array.from({ length: 52 }, (_, index) => index + 1).every((id) =>
      singers.some((idol) => idol.id === id),
    )
  ) {
    return singers.length === 52
      ? "765PRO 全体偶像"
      : "765PRO 全体偶像及嘉宾";
  }
  if (
    singers.length === 39 &&
    singers.every((idol) => idol.id >= 14 && idol.id <= 52)
  ) {
    return "Million Stars";
  }
  if (
    singers.length === 13 &&
    singers.every((idol) => idol.id >= 1 && idol.id <= 13)
  ) {
    return "765PRO Allstars";
  }
  const names = singers.map((idol) => idol.name_zh || idol.name_ja);
  return (
    names.slice(0, 3).join("、") +
    (names.length > 3 ? `等 ${names.length} 位偶像` : "")
  );
}

export function singerOptions(bundles: readonly SongEntry[]): Idol[] {
  const idols = new Map<string, Idol>();
  for (const entry of bundles) {
    for (const idol of entry.song?.default_singers || []) {
      idols.set(idol.code, idol);
    }
  }
  return [...idols.values()].sort((left, right) => left.id - right.id);
}
