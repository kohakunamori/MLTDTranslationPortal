import facts from "../../shared/facts.json";
import type { Counts, Idol } from "../types.ts";
import { IDOL_MAP, IDOLS, SPEAKERS } from "./terms.ts";

export type CategoryId = keyof typeof facts.CATEGORY_RULES;
export type DomainId = keyof typeof facts.DOMAIN_META;
export type ImageCategoryId = keyof typeof facts.IMAGE_CATEGORY_RULES;

export interface CategoryRule {
  id: string;
  domain: string;
  name: string;
  description: string;
  domain_name: string;
  icon: string;
  unit: string;
  entry: string;
}

export interface DomainMeta {
  name: string;
  icon: string;
}

export interface ImageCategoryRule {
  id: string;
  name: string;
  icon: string;
}

function categoryOrder(
  values: readonly string[],
  rules: Readonly<Record<string, CategoryRule>>,
): CategoryId[] {
  return values.filter(
    (value): value is CategoryId => Object.hasOwn(rules, value),
  );
}

function domainOrder(
  values: readonly string[],
  metadata: Readonly<Record<string, DomainMeta>>,
): DomainId[] {
  return values.filter(
    (value): value is DomainId => Object.hasOwn(metadata, value),
  );
}

function imageCategoryOrder(
  values: readonly string[],
  rules: Readonly<Record<string, ImageCategoryRule>>,
): ImageCategoryId[] {
  return values.filter(
    (value): value is ImageCategoryId => Object.hasOwn(rules, value),
  );
}

export const CATEGORY_RULES: Readonly<Record<CategoryId, CategoryRule>> =
  facts.CATEGORY_RULES;
export const CATEGORY_ORDER: readonly CategoryId[] = categoryOrder(
  facts.CATEGORY_ORDER,
  CATEGORY_RULES,
);
export const DOMAIN_META: Readonly<Record<DomainId, DomainMeta>> =
  facts.DOMAIN_META;
export const DOMAIN_ORDER: readonly DomainId[] = domainOrder(
  facts.DOMAIN_ORDER,
  DOMAIN_META,
);
export const EXPORT_DIRECTORY_BY_CATEGORY: Readonly<
  Record<CategoryId, string>
> = facts.EXPORT_DIRECTORY_BY_CATEGORY;
export const IMAGE_CATEGORY_RULES: Readonly<
  Record<ImageCategoryId, ImageCategoryRule>
> = facts.IMAGE_CATEGORY_RULES;
export const IMAGE_CATEGORY_ORDER: readonly ImageCategoryId[] =
  imageCategoryOrder(facts.IMAGE_CATEGORY_ORDER, IMAGE_CATEGORY_RULES);

export function detectImageCategory(
  bundle: string | null | undefined,
): ImageCategoryId | null {
  const normalized = String(bundle || "").toLowerCase();
  if (normalized.startsWith("ex4c")) return "comic";
  if (normalized.startsWith("exwb")) return "whiteboard";
  if (normalized.startsWith("hitokoma")) return "hitokoma";
  if (normalized.includes("stamp")) return "stamp";
  if (normalized.startsWith("title") || /_(title|logo)\b/.test(normalized)) {
    return "title";
  }
  if (
    normalized.includes("tutorial") ||
    normalized.startsWith("specialeventinfo")
  ) {
    return "tutorial";
  }
  if (normalized.startsWith("costume") || normalized.includes("salesinfo")) {
    return "costume";
  }
  if (normalized.startsWith("event")) return "event";
  return null;
}

export function categoryId(
  bundle: string | null | undefined,
  itemKey: string | null | undefined = "",
): CategoryId {
  const normalizedBundle = String(bundle || "").toLowerCase();
  const normalizedKey = String(itemKey || "").toLowerCase();

  if (
    normalizedBundle.startsWith("scrobj_") ||
    normalizedBundle.includes("lyric")
  ) {
    return "lyrics";
  }
  if (
    normalizedBundle.startsWith("event_") &&
    (normalizedBundle.includes("chat") || normalizedKey.includes("chat"))
  ) {
    return "event_chat";
  }
  if (
    normalizedBundle.startsWith("event_") ||
    (normalizedBundle.includes("story") &&
      !normalizedBundle.startsWith("special_"))
  ) {
    return "event_story";
  }
  if (normalizedBundle.startsWith("special_")) return "special_commu";
  if (normalizedBundle === "st_jp.gtx" || normalizedBundle.startsWith("st_")) {
    return "main_commu";
  }
  if (normalizedBundle.startsWith("card_episode_")) return "card_episode";
  if (normalizedBundle.startsWith("card_blst_")) return "card_blog";
  if (normalizedBundle === "cd_jp.gtx" || normalizedBundle.startsWith("cd_")) {
    return "card_skill";
  }
  if (normalizedBundle === "cm_jp.gtx" || normalizedBundle.startsWith("cm_")) {
    return "theater_comm";
  }
  if (normalizedBundle === "mb_jp.gtx" || normalizedBundle.startsWith("mb_")) {
    return "message_board";
  }
  if (normalizedBundle.startsWith("liveresult_")) return "live_result";
  if (normalizedBundle.startsWith("lbonus_")) return "login_bonus";
  if (normalizedBundle.startsWith("birth_bdl")) return "birth_live";
  if (
    normalizedBundle.startsWith("birth_ent") ||
    normalizedBundle.startsWith("birth_")
  ) {
    return "birth_greet";
  }
  return "system_ui";
}

export function detectCategory(
  bundle: string | null | undefined,
  itemKey: string | null | undefined = "",
): CategoryRule {
  return CATEGORY_RULES[categoryId(bundle, itemKey)] || CATEGORY_RULES.system_ui;
}

export function upstreamPathForBundle(
  bundle: string | null | undefined,
  itemKey: string | null | undefined = "",
): string | null {
  const name = String(bundle || "").trim();
  if (!name) return null;
  const base = name.replace(/\.unity3d$/i, "");
  if (!base || /[\\/]/.test(base)) return null;
  const category = categoryId(name, itemKey);
  if (category === "lyrics") return `lyrics/songs/${base}.jsonl`;
  const directory = EXPORT_DIRECTORY_BY_CATEGORY[category];
  return directory ? `locales/${directory}/${base}.jsonl` : null;
}

export function detectIdol(
  bundle: string | null | undefined,
  itemKey: string | null | undefined,
  source = "",
): Idol | null {
  void source;
  if (itemKey) {
    const key = String(itemKey);
    const match = key.match(
      /(?:^|_|(?<=[a-z]))(\d{3}[a-z]{3})(?:_|$|[a-z0-9])/i,
    );
    const matchedCode = match?.[1]?.toLowerCase();
    const matchedIdol = matchedCode ? IDOL_MAP.get(matchedCode) : undefined;
    if (matchedIdol) return matchedIdol;

    for (const [code, speaker] of Object.entries(SPEAKERS)) {
      if (!key.includes(code)) continue;
      const idol = IDOL_MAP.get(code);
      if (idol) return idol;
      return {
        code,
        id: 0,
        name_ja: speaker.name_ja,
        name_zh: speaker.name_zh,
        type: "Guest",
        color: "#666666",
      };
    }
  }
  if (bundle) {
    const match = String(bundle).match(/(\d{3}[a-z]{3})/i);
    const matchedCode = match?.[1]?.toLowerCase();
    const matchedIdol = matchedCode ? IDOL_MAP.get(matchedCode) : undefined;
    if (matchedIdol) return matchedIdol;
  }
  return null;
}

export interface StatusRow {
  status?: string | null;
}

export function statusCounts(rows: readonly StatusRow[]): Counts {
  const counts: Counts = {
    total: 0,
    translated: 0,
    pending: 0,
    untranslated: 0,
    not_needed: 0,
  };
  for (const row of rows) {
    counts.total += 1;
    const status = String(row.status || "").toLowerCase();
    if (status === "accepted") counts.translated += 1;
    else if (status === "pending" || status === "needs_review") {
      counts.pending += 1;
    } else if (status === "not_needed") counts.not_needed += 1;
    else counts.untranslated += 1;
  }
  return counts;
}

export { IDOLS, SPEAKERS, IDOL_MAP };
