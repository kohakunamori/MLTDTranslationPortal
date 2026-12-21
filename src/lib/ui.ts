import { IDOLS, TERMS } from "./terms.ts";
import type { UiDomElementMap } from "../ui-types.ts";

const SVG_NS = "http://www.w3.org/2000/svg";

export type ElementChild = Node | string | number | boolean | null | undefined;
export type ElementChildren = ElementChild | readonly ElementChild[];
export type IconName = "star" | "sparkles" | "link" | "sun" | "moon" | "contrast";

type ClickHandler = (event: MouseEvent) => void;
type InputHandler = (event: InputEvent) => void;

export interface ElementProps {
  class?: string;
  text?: string | number;
  onclick?: ClickHandler;
  oninput?: InputHandler;
  [name: string]:
    | string
    | number
    | boolean
    | null
    | undefined
    | ClickHandler
    | InputHandler;
}

export function $<Key extends keyof UiDomElementMap>(
  id: Key,
): UiDomElementMap[Key];
export function $(id: string): HTMLElement;
export function $(id: string): HTMLElement {
  const node = document.getElementById(id);
  if (node === null) {
    throw new Error(`Portal DOM contract is missing #${id}`);
  }
  return node;
}

export function el<Tag extends keyof HTMLElementTagNameMap>(
  tag: Tag,
  props?: ElementProps,
  children?: ElementChildren,
): HTMLElementTagNameMap[Tag];
export function el(
  tag: string,
  props: ElementProps = {},
  children: ElementChildren = [],
): HTMLElement {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (value === null || value === undefined || value === false) continue;
    if (key === "class") node.className = String(value);
    else if (key === "text") node.textContent = String(value);
    else if (key === "onclick") {
      if (typeof value === "function") node.onclick = value as ClickHandler;
    } else if (key === "oninput") {
      if (typeof value === "function") node.oninput = value as InputHandler;
    } else if (key.startsWith("on")) {
      if (typeof value === "function") {
        node.addEventListener(
          key.slice(2).toLowerCase(),
          value as EventListener,
        );
      }
    } else if (value === true) node.setAttribute(key, "");
    else node.setAttribute(key, String(value));
  }
  for (const child of Array.isArray(children) ? children : [children]) {
    if (child === null || child === undefined || child === false) continue;
    node.append(
      child instanceof Node ? child : document.createTextNode(String(child)),
    );
  }
  return node;
}

const ICON_PATHS: Readonly<Record<IconName, readonly string[]>> = {
  star: [
    "M12 3.2l2.6 5.27 5.82.85-4.21 4.1.99 5.8L12 16.48l-5.2 2.74.99-5.8-4.21-4.1 5.82-.85L12 3.2z",
  ],
  sparkles: [
    "M12 3l1.6 4.4L18 9l-4.4 1.6L12 15l-1.6-4.4L6 9l4.4-1.6L12 3z",
    "M18.5 15l.7 1.8 1.8.7-1.8.7-.7 1.8-.7-1.8-1.8-.7 1.8-.7.7-1.8z",
  ],
  link: [
    "M10 13a5 5 0 0 0 7.07 0l2.12-2.12a5 5 0 0 0-7.07-7.07l-1.06 1.06",
    "M14 11a5 5 0 0 0-7.07 0L4.81 13.12a5 5 0 0 0 7.07 7.07l1.06-1.06",
  ],
  sun: [
    "M12 4v2",
    "M12 18v2",
    "M4 12h2",
    "M18 12h2",
    "M6.34 6.34l1.42 1.42",
    "M16.24 16.24l1.42 1.42",
    "M6.34 17.66l1.42-1.42",
    "M16.24 7.76l1.42-1.42",
    "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8z",
  ],
  moon: [
    "M20 14.2A7.8 7.8 0 0 1 9.8 4a8 8 0 1 0 10.2 10.2z",
  ],
  contrast: ["M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z", "M12 3v18"],
};

/** Create a crisp 16x16 inline stroke SVG without using innerHTML. */
export function svgIcon(
  name: IconName,
  { filled = false, size = 15 }: { filled?: boolean; size?: number } = {},
): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("class", "ui-icon");
  svg.setAttribute("width", String(size));
  svg.setAttribute("height", String(size));
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("fill", filled ? "currentColor" : "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "1.9");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  svg.setAttribute("aria-hidden", "true");
  for (const d of ICON_PATHS[name]) {
    const path = document.createElementNS(SVG_NS, "path");
    path.setAttribute("d", d);
    svg.append(path);
  }
  return svg;
}

export function clear<NodeType extends Element>(node: NodeType): NodeType {
  while (node.firstChild) node.removeChild(node.firstChild);
  return node;
}

let toastTimer: ReturnType<typeof setTimeout> | null = null;

export function clearToastTimer(): void {
  if (toastTimer === null) return;
  clearTimeout(toastTimer);
  toastTimer = null;
}

export function toast(message: string, kind = ""): void {
  const node = $("toast");
  node.textContent = message;
  node.className = `toast ${kind}`.trim();
  node.hidden = false;
  clearToastTimer();
  toastTimer = setTimeout(() => {
    node.hidden = true;
    toastTimer = null;
  }, kind === "err" ? 6000 : 3200);
}

export function hideModal(name: string): void {
  const modal = name === "confirm" ? $("confirm-modal") : $("lightbox");
  modal.hidden = true;
}

export function formatNumber(value: unknown): string {
  return Number(value || 0).toLocaleString("zh-CN");
}

/** Pick dark or light ink that keeps WCAG AA contrast over an idol color swatch. */
export function contrastInk(hex: unknown): "#18181b" | "#ffffff" {
  const clean = String(hex || "").trim().replace(/^#/, "");
  if (!/^[0-9a-fA-F]{6}$/.test(clean)) return "#ffffff";
  const channels = [0, 2, 4].map((index) => {
    const value = parseInt(clean.slice(index, index + 2), 16) / 255;
    return value <= 0.03928
      ? value / 12.92
      : Math.pow((value + 0.055) / 1.055, 2.4);
  });
  const red = channels[0] ?? 1;
  const green = channels[1] ?? 1;
  const blue = channels[2] ?? 1;
  const luminance = 0.2126 * red + 0.7152 * green + 0.0722 * blue;
  return luminance > 0.36 ? "#18181b" : "#ffffff";
}

interface Highlight {
  text: string;
  title: string;
  kind: "idol" | "term";
}

const GAME_TAG =
  /<color=(#[0-9a-fA-F]{3,8}|[a-zA-Z]{3,20})>|<\/color>|<b>|<\/b>/g;
const HIGHLIGHTS: readonly Highlight[] = [
  ...IDOLS.filter((idol) => idol.name_ja).map((idol): Highlight => ({
    text: idol.name_ja,
    title: idol.name_zh || idol.name_ja,
    kind: "idol",
  })),
  ...TERMS.filter((term) => term.source).map((term): Highlight => ({
    text: term.source,
    title: term.target || term.source,
    kind: "term",
  })),
].sort((left, right) => right.text.length - left.text.length);

const HIGHLIGHT_REGEX =
  HIGHLIGHTS.length > 0
    ? new RegExp(
        HIGHLIGHTS.map((item) =>
          item.text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"),
        ).join("|"),
        "g",
      )
    : null;

function appendHighlighted(host: HTMLElement, text: unknown): void {
  const raw = String(text ?? "");
  if (!HIGHLIGHT_REGEX || !raw) {
    host.append(document.createTextNode(raw));
    return;
  }
  let cursor = 0;
  let match: RegExpExecArray | null;
  HIGHLIGHT_REGEX.lastIndex = 0;
  while ((match = HIGHLIGHT_REGEX.exec(raw)) !== null) {
    if (match.index > cursor) {
      host.append(document.createTextNode(raw.slice(cursor, match.index)));
    }
    const hit = HIGHLIGHTS.find((item) => item.text === match?.[0]);
    host.append(
      el(
        "span",
        {
          class: hit?.kind === "idol" ? "idol-hit" : "term-hit",
          title: hit ? `${match[0]} → ${hit.title}` : "",
        },
        match[0],
      ),
    );
    cursor = match.index + match[0].length;
    if (match[0].length === 0) HIGHLIGHT_REGEX.lastIndex += 1;
  }
  if (cursor < raw.length) {
    host.append(document.createTextNode(raw.slice(cursor)));
  }
}

/** Render the whitelisted game markup without assigning innerHTML. */
export function renderRichText(
  text: unknown,
  { highlight = false }: { highlight?: boolean } = {},
): HTMLSpanElement {
  const host = el("span");
  const raw = String(text ?? "");
  const stack: HTMLElement[] = [];
  const appendTo = (node: Node): void => {
    (stack[stack.length - 1] ?? host).append(node);
  };
  const pushText = (value: string): void => {
    if (!value) return;
    if (highlight && (stack.length === 0 || stack[stack.length - 1] === host)) {
      appendHighlighted(host, value);
    } else {
      appendTo(document.createTextNode(value));
    }
  };

  let cursor = 0;
  let match: RegExpExecArray | null;
  GAME_TAG.lastIndex = 0;
  while ((match = GAME_TAG.exec(raw)) !== null) {
    pushText(raw.slice(cursor, match.index));
    cursor = match.index + match[0].length;
    const tag = match[0];
    if (tag === "</color>" || tag === "</b>") {
      stack.pop();
      continue;
    }
    const node =
      tag === "<b>"
        ? el("strong")
        : el("span", {
            class: "game-color",
            style: /^#/.test(match[1] ?? "") ? `color:${match[1] ?? ""}` : "",
          });
    appendTo(node);
    stack.push(node);
  }
  pushText(raw.slice(cursor));
  return host;
}
