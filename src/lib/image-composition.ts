// 拼接布局来自源资源 Sprite 信息，尺寸和坐标都按原始像素校验，不猜裁切顺序。
import type {
  CompositionTransform,
  ImageCanvasBox,
  ImageComposition,
  ImageDimension,
  ImageRect,
} from "./image-types.ts";

export const COMPOSITION_TRANSFORMS = new Set<CompositionTransform>([
  "identity",
  "rotate90",
  "rotate180",
  "rotate270",
  "rotate_ccw90",
  "rotate_cw90",
  "flip_h",
  "flip_v",
]);

const MAX_COMPOSITION_AREA = 16_777_216;

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function isPositiveSafeInteger(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value > 0;
}

function isInteger(value: unknown): value is number {
  return Number.isSafeInteger(value);
}

function isImageDimension(value: unknown): value is ImageDimension {
  return (
    Array.isArray(value) &&
    value.length === 2 &&
    isPositiveSafeInteger(value[0]) &&
    isPositiveSafeInteger(value[1]) &&
    value[0] * value[1] <= MAX_COMPOSITION_AREA
  );
}

function isImageRect(value: unknown): value is ImageRect {
  return (
    Array.isArray(value) &&
    value.length === 4 &&
    value.every(isInteger)
  );
}

function isImageCanvasBox(value: unknown): value is ImageCanvasBox {
  return (
    Array.isArray(value) &&
    value.length === 4 &&
    value.every(isInteger)
  );
}

function isCompositionTransform(
  value: unknown,
): value is CompositionTransform {
  switch (value) {
    case "identity":
    case "rotate90":
    case "rotate180":
    case "rotate270":
    case "rotate_ccw90":
    case "rotate_cw90":
    case "flip_h":
    case "flip_v":
      return true;
    default:
      return false;
  }
}

function isImageComposition(value: unknown): value is ImageComposition {
  if (
    !isRecord(value) ||
    !isImageDimension(value.source_size) ||
    !isImageDimension(value.size) ||
    !Array.isArray(value.regions) ||
    !value.regions.length
  ) {
    return false;
  }
  return value.regions.every(
    (region) =>
      isRecord(region) &&
      isImageRect(region.rect) &&
      isImageCanvasBox(region.canvas_box) &&
      isCompositionTransform(region.transform),
  );
}

export function validateComposition(recipe: unknown): ImageComposition {
  if (
    !isRecord(recipe) ||
    !isImageDimension(recipe.source_size) ||
    !isImageDimension(recipe.size) ||
    !Array.isArray(recipe.regions) ||
    !recipe.regions.length
  ) {
    throw new Error("图片拼接布局缺少合法尺寸或片段");
  }
  const boxes: ImageCanvasBox[] = [];
  for (const region of recipe.regions) {
    if (!isRecord(region)) {
      throw new Error("图片拼接片段或变换非法");
    }
    const { rect, canvas_box: box, transform } = region;
    if (
      !isImageRect(rect) ||
      !isImageCanvasBox(box) ||
      !isCompositionTransform(transform)
    ) {
      throw new Error("图片拼接片段或变换非法");
    }
    const [x, y, width, height] = rect;
    const [left, top, right, bottom] = box;
    const swap = [
      "rotate90",
      "rotate270",
      "rotate_ccw90",
      "rotate_cw90",
    ].includes(transform);
    if (
      x < 0 ||
      y < 0 ||
      width <= 0 ||
      height <= 0 ||
      x + width > recipe.source_size[0] ||
      y + height > recipe.source_size[1] ||
      left < 0 ||
      top < 0 ||
      right > recipe.size[0] ||
      bottom > recipe.size[1] ||
      right - left !== (swap ? height : width) ||
      bottom - top !== (swap ? width : height)
    ) {
      throw new Error("图片拼接片段越界或旋转尺寸不一致");
    }
    if (
      boxes.some(
        ([boxLeft, boxTop, boxRight, boxBottom]) =>
          left < boxRight &&
          right > boxLeft &&
          top < boxBottom &&
          bottom > boxTop,
      )
    ) {
      throw new Error("图片拼接目标片段重叠");
    }
    boxes.push(box);
  }
  if (isImageComposition(recipe)) return recipe;
  throw new Error("图片拼接片段或变换非法");
}
