import { errorMessage, isRecord } from "../types.ts";
import {
  searchCorpus,
  type SearchCorpusResult,
  type SearchFilters,
  type SearchProgress,
} from "./search-core.ts";

export type SearchWorkerRequestId = string | number;

export interface SearchWorkerRequest {
  id: SearchWorkerRequestId;
  root: string;
  filters?: SearchFilters;
  cancel?: boolean;
}

type SearchWorkerPayload =
  | {
      progress: SearchProgress;
    }
  | {
      result: SearchCorpusResult;
    }
  | {
      error: string;
    };

export type SearchWorkerResponse = SearchWorkerPayload & {
  id: SearchWorkerRequestId;
};

interface SearchWorkerScope {
  onmessage: ((event: MessageEvent<unknown>) => Promise<void>) | null;
  postMessage(message: SearchWorkerResponse): void;
}

declare const self: SearchWorkerScope;

let controller: AbortController | undefined;
let active: SearchWorkerRequestId | undefined;

type ParsedSearchWorkerRequest =
  | {
      id: SearchWorkerRequestId;
      root: string;
      filters: SearchFilters;
      cancel: false;
    }
  | {
      id: SearchWorkerRequestId;
      root: "";
      cancel: true;
    };

async function read(url: URL, signal: AbortSignal): Promise<unknown> {
  const response = await fetch(url, { signal, cache: "no-cache" });
  if (!response.ok) {
    throw new Error("搜索资料暂时无法载入，请稍后重试。");
  }
  return response.json();
}

function parseRequest(value: unknown): ParsedSearchWorkerRequest | null {
  if (!isRecord(value)) return null;
  const id = value.id;
  if (typeof id !== "string" && typeof id !== "number") return null;
  if (value.cancel === true) return { id, root: "", cancel: true };
  if (typeof value.root !== "string") return null;
  return {
    id,
    root: value.root,
    filters: parseFilters(value.filters),
    cancel: false,
  };
}

function parseFilters(value: unknown): SearchFilters {
  if (!isRecord(value)) return {};
  const filters: SearchFilters = {};
  if (typeof value.keyword === "string") filters.keyword = value.keyword;
  if (typeof value.idol === "string") filters.idol = value.idol;
  if (typeof value.status === "string") filters.status = value.status;
  if (Array.isArray(value.categories)) {
    filters.categories = value.categories.filter(
      (category): category is string => typeof category === "string",
    );
  }
  return filters;
}

self.onmessage = async ({ data }: MessageEvent<unknown>) => {
  controller?.abort();
  const requestData = parseRequest(data);
  if (!requestData || requestData.cancel) return;

  const request = requestData.id;
  active = request;
  controller = new AbortController();
  const signal = controller.signal;
  const send = (value: SearchWorkerPayload): void => {
    if (active === request && !signal.aborted) {
      self.postMessage({ id: request, ...value });
    }
  };

  try {
    const root = new URL(requestData.root);
    const manifest = await read(new URL("search/index.json", root), signal);
    const result = await searchCorpus({
      manifest,
      filters: requestData.filters,
      signal,
      fetchShard: (file, shardSignal) =>
        read(new URL(file, root), shardSignal || signal),
      onProgress: (progress) => send({ progress }),
    });
    send({ result });
  } catch (error) {
    if (!signal.aborted) send({ error: errorMessage(error) });
  }
};
