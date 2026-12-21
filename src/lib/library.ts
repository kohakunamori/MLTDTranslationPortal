import type { SongEntry } from "./songs.ts";
import { versionsOf } from "./songs.ts";

export const SONG_TYPES = {
  Princess: "Princess",
  Fairy: "Fairy",
  Angel: "Angel",
  All: "全属性",
} as const;

export const CAST_TYPES = {
  solo: "独唱",
  unit: "组合",
  all: "全员",
  unknown: "演唱资料待补充",
} as const;

export type SongCastType = keyof typeof CAST_TYPES;

export interface SongFilters {
  idol?: string;
  attribute?: string;
  cast?: SongCastType | "";
}

export function castType(entry: Pick<SongEntry, "song">): SongCastType {
  const ids = new Set(
    (entry.song?.default_singers || []).map((idol) => idol.id),
  );
  if (!ids.size) return "unknown";
  if (
    Array.from({ length: 52 }, (_, index) => index + 1).every((id) =>
      ids.has(id),
    ) ||
    (ids.size === 39 &&
      Array.from({ length: 39 }, (_, index) => index + 14).every((id) =>
        ids.has(id),
      )) ||
    (ids.size === 13 &&
      Array.from({ length: 13 }, (_, index) => index + 1).every((id) =>
        ids.has(id),
      ))
  ) {
    return "all";
  }
  return ids.size === 1 ? "solo" : "unit";
}

// Apply these predicates to one version. Combining unrelated versions can
// otherwise make a solo song appear to have a duet by the selected idol.
export function matchingVersions<T extends SongEntry>(
  entry: T,
  { idol = "", attribute = "", cast = "" }: SongFilters = {},
): SongEntry[] {
  return versionsOf(entry).filter(
    (version) =>
      (!idol ||
        version.song?.default_singers?.some((singer) => singer.code === idol)) &&
      (!attribute || version.song?.type === attribute) &&
      (!cast || castType(version) === cast),
  );
}

export function filterSongPresentation<T extends SongEntry>(
  entries: readonly T[],
  filters: SongFilters = {},
): T[] {
  return entries.filter((entry) => matchingVersions(entry, filters).length > 0);
}

export interface ReadableLabelEntry extends SongEntry {
  label?: string;
  title?: { name_ja?: string; name_zh?: string };
}

export function readableLabel(entry: ReadableLabelEntry): string {
  if (entry.category === "lyrics" && !entry.song?.name_ja) {
    return `曲名待确认（${entry.base || entry.bundle || "未知资源"}）`;
  }
  return (
    entry.title?.name_zh ||
    entry.title?.name_ja ||
    entry.label ||
    entry.song?.name_zh ||
    entry.song?.name_ja ||
    entry.base ||
    "未命名内容"
  );
}

export interface TopicChapter {
  file: string;
  [key: string]: unknown;
}

export interface ChapterTopic<T extends TopicChapter = TopicChapter> {
  chapters?: T[];
  continuous?: boolean;
}

export interface ChapterContext<T extends TopicChapter = TopicChapter> {
  previous: T | null;
  next: T | null;
  index: number;
}

export function chapterContext<T extends TopicChapter>(
  topic: ChapterTopic<T> | null | undefined,
  file: string,
): ChapterContext<T> {
  const chapters = topic?.chapters || [];
  const index = chapters.findIndex((entry) => entry.file === file);
  if (index < 0 || !topic?.continuous) {
    return { previous: null, next: null, index };
  }
  return {
    previous: chapters[index - 1] || null,
    next: chapters[index + 1] || null,
    index,
  };
}

export interface LyricLine {
  source: string;
  translation?: string | null;
  [key: string]: unknown;
}

export interface AlignmentOptions {
  ignoreWhitespace?: boolean;
}

export type AlignmentKind =
  | "same"
  | "translation"
  | "changed"
  | "removed"
  | "added";

export interface AlignmentOperation<
  L extends LyricLine,
  R extends LyricLine,
> {
  left: L | null;
  right: R | null;
  kind: AlignmentKind;
}

interface PendingOperation<L extends LyricLine, R extends LyricLine> {
  left: L | null;
  right: R | null;
  kind?: "same-source";
}

export function alignLyrics<L extends LyricLine, R extends LyricLine>(
  left: readonly L[] | null | undefined,
  right: readonly R[] | null | undefined,
  { ignoreWhitespace = false }: AlignmentOptions = {},
): AlignmentOperation<L, R>[] {
  const key = (line: LyricLine): string =>
    ignoreWhitespace
      ? String(line.source || "").replace(/\s+/g, "")
      : String(line.source || "");
  const a = left || [];
  const b = right || [];
  if (a.length * b.length > 4_000_000) {
    throw new Error("歌词过长，请选择较短的版本进行对照。");
  }

  const width = b.length + 1;
  const matrix = new Uint32Array((a.length + 1) * width);
  for (let i = a.length - 1; i >= 0; i -= 1) {
    for (let j = b.length - 1; j >= 0; j -= 1) {
      const currentLeft = a[i];
      const currentRight = b[j];
      matrix[i * width + j] =
        currentLeft &&
        currentRight &&
        key(currentLeft) === key(currentRight)
        ? (matrix[(i + 1) * width + j + 1] ?? 0) + 1
        : Math.max(
            matrix[(i + 1) * width + j] ?? 0,
            matrix[i * width + j + 1] ?? 0,
          );
    }
  }

  const operations: PendingOperation<L, R>[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    const currentLeft = a[i];
    const currentRight = b[j];
    if (
      currentLeft !== undefined &&
      currentRight !== undefined &&
      key(currentLeft) === key(currentRight)
    ) {
      operations.push({
        left: currentLeft,
        right: currentRight,
        kind: "same-source",
      });
      i += 1;
      j += 1;
    } else if (
      currentLeft !== undefined &&
      (currentRight === undefined ||
        (matrix[(i + 1) * width + j] ?? 0) >=
          (matrix[i * width + j + 1] ?? 0))
    ) {
      operations.push({ left: currentLeft, right: null });
      i += 1;
    } else {
      operations.push({ left: null, right: currentRight ?? null });
      j += 1;
    }
  }

  const output: AlignmentOperation<L, R>[] = [];
  for (let offset = 0; offset < operations.length; ) {
    const operation = operations[offset];
    if (!operation) break;
    if (operation.kind === "same-source") {
      const alignedLeft = operation.left;
      const alignedRight = operation.right;
      if (alignedLeft && alignedRight) {
        const sameTranslation =
          String(alignedLeft.translation || "") ===
          String(alignedRight.translation || "");
        output.push({
          left: alignedLeft,
          right: alignedRight,
          kind: sameTranslation ? "same" : "translation",
        });
      }
      offset += 1;
      continue;
    }

    const removed: L[] = [];
    const added: R[] = [];
    while (
      offset < operations.length &&
      operations[offset]?.kind !== "same-source"
    ) {
      const next = operations[offset];
      offset += 1;
      if (!next) continue;
      if (next.left) removed.push(next.left);
      else if (next.right) added.push(next.right);
    }
    for (
      let index = 0;
      index < Math.max(removed.length, added.length);
      index += 1
    ) {
      const removedLine = removed[index] ?? null;
      const addedLine = added[index] ?? null;
      output.push({
        left: removedLine,
        right: addedLine,
        kind:
          removedLine && addedLine
            ? "changed"
            : removedLine
              ? "removed"
              : "added",
      });
    }
  }
  return output;
}
