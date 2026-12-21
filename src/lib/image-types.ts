import type { ImageSubmissionRecord } from "./write-types.ts";

export type ImageTaskSide = "original" | "localized" | "submission";

export type ImageStatusId =
  | "localized"
  | "original_only"
  | "pending"
  | "derived"
  | "not_needed";

export interface ImageStatusMetadata {
  name: string;
  badge: string;
}

export type CompositionTransform =
  | "identity"
  | "rotate90"
  | "rotate180"
  | "rotate270"
  | "rotate_ccw90"
  | "rotate_cw90"
  | "flip_h"
  | "flip_v";

export type ImageDimension = readonly [width: number, height: number];
export type ImageRect = readonly [x: number, y: number, width: number, height: number];
export type ImageCanvasBox = readonly [
  left: number,
  top: number,
  right: number,
  bottom: number,
];

export interface ImageCompositionRegion {
  rect: ImageRect;
  canvas_box: ImageCanvasBox;
  transform: CompositionTransform;
}

// Mirrors one recipe in shared/image-compositions.json. The JSON file remains
// the generation-time SSOT while this contract covers browser-side validation.
export interface ImageComposition {
  source_size: ImageDimension;
  size: ImageDimension;
  regions: ImageCompositionRegion[];
}

export interface ImageTask {
  task_id?: string;
  bundle?: string | null;
  kind?: string | null;
  category?: string;
  category_name?: string | null;
  status?: string;
  submission?: ImageSubmissionRecord | null;
  has_localized?: boolean;
  localized_path?: string | null;
  localized_url?: string | null;
  submission_url?: string | null;
  original_url?: string | null;
  original_path?: string | null;
  original_sha256?: string | null;
  original_published?: boolean;
  thumbnail_parent?: string | null;
  width?: number;
  height?: number;
  image_layout?: string | null;
  // Older generated data used a boolean marker; rendering validates the
  // source-bound recipe at the call site and refuses malformed shapes.
  composition?: ImageComposition | boolean | null;
  [key: string]: unknown;
}

export interface FilterableImageTask extends ImageTask {
  task_id: string;
  width: number;
  height: number;
}

export type ImageSortId = "default" | "size" | "name";
export type ImageStatusFilter =
  | "all"
  | "submitted"
  | "unlocalized"
  | ImageStatusId;
export type ImageOriginalFilter = "all" | "available" | "missing";

export interface ImageFilters {
  category?: string;
  status?: ImageStatusFilter;
  keyword?: string;
  sort?: ImageSortId;
  original?: ImageOriginalFilter;
}
