import facts from "../../shared/facts.json";
import type { Idol, Speaker, Song, Term } from "../types.ts";

export type SongType = "All" | "Princess" | "Fairy" | "Angel";

export interface SongMasterEntry extends Song {
  name_ja: string;
}

export type SongMaster = Record<string, SongMasterEntry>;
export type SpeakerMap = Record<string, Speaker>;

export const TERMS: readonly Term[] = facts.TERMS;
export const IDOLS: readonly Idol[] = facts.IDOLS;
export const SPEAKERS: Readonly<SpeakerMap> = facts.SPEAKERS;

export const IDOL_MAP: ReadonlyMap<string, Idol> = new Map(
  IDOLS.map((idol) => [idol.code, idol]),
);

export const SONG_MASTER: Readonly<SongMaster> = facts.SONG_MASTER;
export const SONG_MASTER_EXTRA: Readonly<SongMaster> = facts.SONG_MASTER_EXTRA;
export const SONG_VARIANT_OVERRIDES: Readonly<Record<string, string>> =
  facts.SONG_VARIANT_OVERRIDES;
