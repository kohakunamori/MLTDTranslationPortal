import songVariantFacts from "../../shared/song-variants.json";
import type { Idol } from "../types.ts";
import {
  IDOLS,
  SPEAKERS,
  SONG_MASTER,
  SONG_MASTER_EXTRA,
  SONG_VARIANT_OVERRIDES,
  type SongMasterEntry,
} from "./terms.ts";

export interface CapturedSongMetadata {
  name_ja: string;
  mst_song_id?: number;
  type?: string;
}

export interface SongDetailsInput {
  songs?: Readonly<Record<string, CapturedSongMetadata>>;
  variants?: Readonly<Record<string, string>>;
  default_singers?: Readonly<Record<string, readonly number[]>>;
}

export interface SongVariantFacts extends SongDetailsInput {
  schema_version: number;
  note: string;
  source: { asset_version: string };
  songs: Readonly<Record<string, CapturedSongMetadata>>;
  variants: Readonly<Record<string, string>>;
  default_singers: Readonly<Record<string, readonly number[]>>;
}

export interface ResolvedSong extends SongMasterEntry {
  variant_of: string | null;
  canonical_key: string;
  default_singer_ids: number[];
  default_singers: Idol[];
}

export type SongResolver = (bundle: string | null | undefined) => ResolvedSong | null;

export const SONG_VARIANT_DETAILS: SongVariantFacts = songVariantFacts;

const masters: Readonly<Record<string, SongMasterEntry>> = {
  ...SONG_MASTER_EXTRA,
  ...SONG_MASTER,
};

const idols = new Map<number, Idol>(
  IDOLS.map((idol) => [idol.id, idol] as const),
);
for (const [code, speaker] of Object.entries(SPEAKERS)) {
  if (!/^20\d/.test(code)) continue;
  const id = Number(code.slice(0, 3));
  idols.set(id, {
    id,
    code,
    name_ja: speaker.name_ja,
    name_zh: speaker.name_zh,
    type: "Guest",
    color: "#0f766e",
  });
}

function mergeDetails(details: SongDetailsInput): SongVariantFacts {
  return {
    schema_version: SONG_VARIANT_DETAILS.schema_version,
    note: SONG_VARIANT_DETAILS.note,
    source: SONG_VARIANT_DETAILS.source,
    songs: { ...SONG_VARIANT_DETAILS.songs, ...details.songs },
    variants: {
      ...SONG_VARIANT_DETAILS.variants,
      ...details.variants,
    },
    default_singers: {
      ...SONG_VARIANT_DETAILS.default_singers,
      ...details.default_singers,
    },
  };
}

// Captured facts refresh Japanese titles, IDs, and attributes; curated Chinese
// titles stay local. A version's cast belongs to that version and is never
// borrowed from its parent.
export function createSongResolver(details: SongDetailsInput = {}): SongResolver {
  const merged = mergeDetails(details);
  const songs: Record<string, SongMasterEntry> = { ...masters };
  for (const [code, captured] of Object.entries(merged.songs)) {
    if (
      !captured ||
      typeof captured.name_ja !== "string" ||
      !captured.name_ja.trim()
    ) {
      throw new Error(`曲目资料缺少正式曲名：${code}`);
    }
    const song: SongMasterEntry = {
      ...masters[code],
      bundle: `scrobj_${code}.unity3d`,
      name_ja: captured.name_ja,
    };
    if (
      Number.isInteger(captured.mst_song_id) &&
      Number(captured.mst_song_id) > 0
    ) {
      song.mst_song_id = Number(captured.mst_song_id);
    }
    if (
      captured.type === "All" ||
      captured.type === "Princess" ||
      captured.type === "Fairy" ||
      captured.type === "Angel"
    ) {
      song.type = captured.type;
    }
    songs[code] = song;
  }

  const variants: Record<string, string> = {
    ...merged.variants,
    ...SONG_VARIANT_OVERRIDES,
  };
  for (const [code, parent] of Object.entries(variants)) {
    if (code === parent || !songs[parent]) {
      throw new Error(`曲目版本关系无效：${code} -> ${parent}`);
    }
  }

  return (bundle) => {
    const code = String(bundle)
      .replace(/^scrobj_/i, "")
      .replace(/\.unity3d$/i, "")
      .toLowerCase();
    const direct = songs[code];
    const parent = variants[code];
    const song = direct || (parent ? songs[parent] : undefined);
    if (!song) return null;

    const singerIds = [
      ...(merged.default_singers[code] ??
        masters[code]?.default_singer_ids ??
        []),
    ];
    return {
      ...song,
      variant_of: direct ? null : (parent ?? null),
      canonical_key: direct ? code : (parent ?? code),
      default_singer_ids: singerIds,
      default_singers: singerIds
        .map((id) => idols.get(id))
        .filter((idol): idol is Idol => idol !== undefined),
    };
  };
}
