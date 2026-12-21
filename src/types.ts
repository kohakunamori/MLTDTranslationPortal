export type JsonValue = null | boolean | number | string | JsonValue[] | { [key: string]: JsonValue };
export type JsonRecord = Record<string, JsonValue>;

export interface Idol {
  id: number;
  code: string;
  name_ja: string;
  name_zh: string;
  type: string;
  color: string;
}

export interface Term { source: string; target: string; category: string }
export interface Speaker { name_ja: string; name_zh: string }

export interface Song {
  bundle?: string;
  name_ja: string;
  name_zh?: string;
  mst_song_id?: number;
  type?: string;
  canonical_key?: string;
  variant_of?: string | null;
  default_singer_ids?: number[];
  default_singers?: Idol[];
}

export interface EditTarget {
  kind: string;
  repo: string;
  ref: string;
  path: string;
  identity_field?: string;
  source_field?: string;
  translation_field?: string;
  status_field?: string;
}

export interface BundleLine {
  index: number;
  slot_index?: number | null;
  item_key: string;
  source: string;
  translation: string | null;
  status: string;
  idol_code: string | null;
  source_sha256: string;
  line: number;
  category?: string;
  edit_path?: string;
  manifest_index?: number;
}

export interface Counts {
  total: number;
  translated: number;
  pending: number;
  untranslated: number;
  not_needed: number;
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
