import type {
  BundleData,
  BundlePage,
  BundleRecord,
  LibraryIndex,
} from "./lib/data.ts";
import type { SongEntry } from "./lib/songs.ts";
import type { SongFilters } from "./lib/library.ts";
import type { SearchResult } from "./lib/search-core.ts";
import type { BundleLine, EditTarget, Idol, JsonRecord, Song } from "./types.ts";

export type ViewName =
  | "overview"
  | "catalogue"
  | "read"
  | "images"
  | "settings"
  | "idols"
  | "idol"
  | "topics"
  | "topic"
  | "personal"
  | "compare"
  | "search";

export type RouteParams = Record<string, string>;

export interface LibraryTopicRef {
  id: string;
  file?: string;
  kind: string;
  label: string;
  order?: number | null;
  edition?: number;
  chapter_label: string;
}

export interface LibraryCardEntry extends SongEntry {
  [key: string]: unknown;
  id?: string;
  file: string;
  bundle?: string;
  category: string;
  reading_category?: string;
  label?: string;
  summary?: string;
  title?: { name_ja?: string; name_zh?: string };
  topic?: LibraryTopicRef | null;
  participants?: string[];
  pages?: BundlePage[];
}

export type FavoriteEntry = SongEntry & {
  id?: string;
  label?: string;
};

export interface LibraryIdolCounts {
  songs: number;
  stories: number;
  birthday: number;
  other: number;
}

export interface LibraryIdol extends Idol {
  file: string;
  counts: LibraryIdolCounts;
}

export interface LibraryTopicSummary {
  id: string;
  file: string;
  kind: string;
  label: string;
  count: number;
  continuous: boolean;
  excerpt: string;
}

export interface LibraryIndexView extends Omit<LibraryIndex, "idols" | "topics"> {
  idols?: LibraryIdol[];
  topics?: LibraryTopicSummary[];
}

export interface LibraryIdolFile {
  idol: Idol;
  songs: LibraryCardEntry[];
  stories: LibraryCardEntry[];
  birthday: LibraryCardEntry[];
  other: LibraryCardEntry[];
}

export interface LibraryTopicFile {
  id: string;
  file?: string;
  kind: string;
  label: string;
  continuous?: boolean;
  chapters: LibraryCardEntry[];
  related?: LibraryCardEntry[];
}

export interface ReadBundleLine extends BundleLine {
  idol?: Idol;
}

export interface ReadBundleView extends Omit<BundleData, "versions"> {
  bundle: string;
  file: string;
  category: string;
  reading_category?: string;
  channel?: string;
  title?: { name_ja?: string; name_zh?: string };
  summary?: string;
  song?: Song;
  topic?: LibraryTopicRef | null;
  participants?: string[];
  versions?: LibraryCardEntry[];
  lines?: ReadBundleLine[];
  edit?: EditTarget;
}

export interface LibraryUiState {
  view: ViewName;
  read: {
    file: string;
    bundle: ReadBundleView | null;
    bundlePage: number;
  };
}

export interface LibraryUiDependencies {
  navigate: (
    view: string,
    params?: Record<string, string | number | null | undefined>,
  ) => void;
  renderPager: (
    host: HTMLElement,
    page: number,
    totalPages: number,
    onGo: (page: number) => void,
  ) => void;
  toast: (message: string, kind?: string) => void;
  renderSongCard: (
    song: SongEntry,
    idol?: string,
    compact?: boolean,
    filters?: SongFilters,
  ) => HTMLElement;
  state: LibraryUiState;
}

export interface SearchViewState {
  results: SearchResult[];
  page: number;
  query: string;
}

/**
 * Static element contract for IDs owned by the portal shell.
 *
 * The legacy controller looks up its controls by stable IDs from index.html.
 * Keeping that mapping in one place lets the migrated TypeScript controller
 * fail during compilation when a control kind changes, while `$()` still
 * performs the runtime existence check.
 */
export interface UiDomElementMap {
  "ai-clear": HTMLButtonElement;
  "ai-endpoint": HTMLInputElement;
  "ai-form": HTMLFormElement;
  "ai-key": HTMLInputElement;
  "ai-model": HTMLInputElement;
  "ai-save": HTMLButtonElement;
  "ai-status": HTMLElement;
  "ai-test": HTMLButtonElement;
  "bundle-list": HTMLElement;
  "btn-reload-data": HTMLButtonElement;
  "catalogue-back": HTMLButtonElement;
  "catalogue-empty": HTMLElement;
  "catalogue-meta": HTMLElement;
  "catalogue-pager": HTMLElement;
  "catalogue-results": HTMLElement;
  "catalogue-title": HTMLElement;
  "category-empty": HTMLElement;
  "category-grid": HTMLElement;
  "compare-left": HTMLSelectElement;
  "compare-lines": HTMLElement;
  "compare-only": HTMLInputElement;
  "compare-right": HTMLSelectElement;
  "compare-summary": HTMLElement;
  "compare-title": HTMLElement;
  "compare-whitespace": HTMLInputElement;
  "confirm-body": HTMLElement;
  "confirm-modal": HTMLElement;
  "confirm-ok": HTMLButtonElement;
  "domain-tabs": HTMLElement;
  "fatal": HTMLElement;
  "fatal-detail": HTMLElement;
  "filter-category": HTMLSelectElement;
  "filter-channel": HTMLSelectElement;
  "filter-idol": HTMLSelectElement;
  "filter-idol-label": HTMLElement;
  "filter-keyword": HTMLInputElement;
  "filter-song-attribute": HTMLSelectElement;
  "filter-song-attribute-field": HTMLElement;
  "filter-song-cast": HTMLSelectElement;
  "filter-song-cast-field": HTMLElement;
  "filter-song-group": HTMLInputElement;
  "filter-song-group-field": HTMLElement;
  "filter-sort": HTMLSelectElement;
  "filter-status": HTMLSelectElement;
  "header-nav": HTMLElement;
  "header-subtitle": HTMLElement;
  "hero-header": HTMLElement;
  "hero-header-bg": HTMLElement;
  "hero-meta": HTMLElement;
  "hero-progress": HTMLElement;
  "hero-progress-value": HTMLElement;
  "hero-random-song": HTMLButtonElement;
  "hero-ribbon-text": HTMLElement;
  "hero-untranslated": HTMLButtonElement;
  "idol-content": HTMLElement;
  "idol-description": HTMLElement;
  "idol-name": HTMLElement;
  "idol-tabs": HTMLElement;
  "idols-count": HTMLElement;
  "idols-form": HTMLFormElement;
  "idols-list": HTMLElement;
  "idols-query": HTMLInputElement;
  "image-category-tabs": HTMLElement;
  "image-empty": HTMLElement;
  "image-grid": HTMLElement;
  "image-original": HTMLSelectElement;
  "image-pager": HTMLElement;
  "image-reset": HTMLButtonElement;
  "image-results": HTMLElement;
  "image-review-feedback": HTMLElement;
  "image-search": HTMLInputElement;
  "image-sort": HTMLSelectElement;
  "image-status": HTMLSelectElement;
  "image-submit-candidate": HTMLCanvasElement;
  "image-submit-file": HTMLInputElement;
  "image-submit-form": HTMLFormElement;
  "image-submit-message": HTMLElement;
  "image-submit-modal": HTMLElement;
  "image-submit-note": HTMLTextAreaElement;
  "image-submit-original": HTMLCanvasElement;
  "image-submit-save": HTMLButtonElement;
  "image-submit-size": HTMLElement;
  "image-submit-title": HTMLElement;
  "image-summary": HTMLElement;
  "images-coverage-note": HTMLElement;
  "images-meta": HTMLElement;
  "lightbox": HTMLElement;
  "lightbox-download": HTMLAnchorElement;
  "lightbox-download-original": HTMLAnchorElement;
  "lightbox-figure-localized": HTMLElement;
  "lightbox-figure-original": HTMLElement;
  "lightbox-image": HTMLCanvasElement;
  "lightbox-image-missing": HTMLElement;
  "lightbox-meta": HTMLElement;
  "lightbox-mode-compare": HTMLButtonElement;
  "lightbox-mode-localized": HTMLButtonElement;
  "lightbox-mode-original": HTMLButtonElement;
  "lightbox-next": HTMLButtonElement;
  "lightbox-original": HTMLCanvasElement;
  "lightbox-original-missing": HTMLElement;
  "lightbox-prev": HTMLButtonElement;
  "lightbox-review-actions": HTMLElement;
  "lightbox-title": HTMLElement;
  "line-list": HTMLOListElement;
  "logo-home": HTMLAnchorElement;
  main: HTMLElement;
  "nav-menu-toggle": HTMLButtonElement;
  "pat-clear": HTMLButtonElement;
  "pat-create-classic": HTMLAnchorElement;
  "pat-create-fine": HTMLAnchorElement;
  "pat-form": HTMLFormElement;
  "pat-guide-repo": HTMLElement;
  "pat-input": HTMLInputElement;
  "pat-save": HTMLButtonElement;
  "pat-status": HTMLElement;
  "pat-toggle-vis": HTMLButtonElement;
  "pat-verify": HTMLButtonElement;
  "personal-clear": HTMLButtonElement;
  "personal-export": HTMLButtonElement;
  "personal-favorites": HTMLElement;
  "personal-favorites-count": HTMLElement;
  "personal-import": HTMLInputElement;
  "personal-note": HTMLElement;
  "personal-recent": HTMLElement;
  "personal-recent-count": HTMLElement;
  "read-back": HTMLButtonElement;
  "read-counts": HTMLElement;
  "read-display": HTMLSelectElement;
  "read-empty": HTMLElement;
  "read-highlight": HTMLInputElement;
  "read-idol-links": HTMLElement;
  "read-idols-block": HTMLElement;
  "read-meta": HTMLElement;
  "read-page-info": HTMLElement;
  "read-page-nav": HTMLElement;
  "read-page-next": HTMLButtonElement;
  "read-page-prev": HTMLButtonElement;
  "read-page-select": HTMLSelectElement;
  "read-page-total": HTMLElement;
  "read-pager": HTMLElement;
  "read-personal-actions": HTMLElement;
  "read-related": HTMLElement;
  "read-search": HTMLInputElement;
  "read-size": HTMLSelectElement;
  "read-song-options": HTMLElement;
  "read-song-singers": HTMLElement;
  "read-song-singers-summary": HTMLElement;
  "read-song-version": HTMLSelectElement;
  "read-status": HTMLSelectElement;
  "read-title": HTMLElement;
  "read-window": HTMLElement;
  "search-cancel": HTMLButtonElement;
  "search-form": HTMLFormElement;
  "search-idol": HTMLSelectElement;
  "search-pager": HTMLElement;
  "search-query": HTMLInputElement;
  "search-results": HTMLElement;
  "search-scope": HTMLSelectElement;
  "search-state": HTMLSelectElement;
  "search-status": HTMLElement;
  "settings-reload": HTMLButtonElement;
  "settings-sources": HTMLElement;
  "song-attribute": HTMLSelectElement;
  "song-cast": HTMLSelectElement;
  "song-grid": HTMLElement;
  "song-grid-count": HTMLElement;
  "song-grid-empty": HTMLElement;
  "song-grid-pager": HTMLElement;
  "song-group": HTMLInputElement;
  "song-idol": HTMLSelectElement;
  "song-search": HTMLInputElement;
  "stat-row": HTMLElement;
  "theme-toggle": HTMLButtonElement;
  "topic-content": HTMLElement;
  "topic-description": HTMLElement;
  "topic-name": HTMLElement;
  "topics-count": HTMLElement;
  "topics-form": HTMLFormElement;
  "topics-kind": HTMLSelectElement;
  "topics-list": HTMLElement;
  "topics-query": HTMLInputElement;
  toast: HTMLElement;
  "write-chip": HTMLElement;
}

export interface PortalTestHooks {
  [name: string]: unknown;
}

declare global {
  interface Window {
    __portalTestHooks?: PortalTestHooks;
  }
}
