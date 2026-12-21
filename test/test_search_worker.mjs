import assert from "node:assert/strict";

const originalSelf = Object.getOwnPropertyDescriptor(globalThis, "self");
const originalFetch = globalThis.fetch;
const messages = [];
const workerScope = {
  onmessage: null,
  postMessage(...args) {
    assert.equal(args.length, 1, "Dedicated Workers send a message without a Window targetOrigin");
    messages.push(structuredClone(args[0]));
  },
};
Object.defineProperty(globalThis, "self", { value: workerScope, configurable: true });

try {
  globalThis.fetch = async (url) => {
    const pathname = new URL(url).pathname;
    if (pathname.endsWith("search/index.json")) {
      return Response.json({ shards: [{ file: "search/lyrics.json", category: "lyrics" }] });
    }
    assert.equal(pathname, "/data/search/lyrics.json");
    return Response.json({
      files: [["bundles/lyrics/song.json", "lyrics", "歌曲", 1]],
      rows: [[0, 7, "slot_7", "音楽の時間", "音乐时间", "translated"]],
    });
  };
  await import("../src/lib/search-worker.ts");
  assert.equal(typeof workerScope.onmessage, "function");
  await workerScope.onmessage({ data: { id: 42, root: "https://fixture.invalid/data/", filters: { keyword: "音楽" } } });
  assert.equal(messages.length, 2, "A successful search reports progress and a terminal result");
  assert.deepEqual(messages.map(({ id }) => id), [42, 42]);
  assert.equal(messages[0].progress.total, 1);
  assert.equal(messages[1].result.total, 1);
  assert.equal(messages[1].result.results[0].line, "slot_7");

  messages.length = 0;
  globalThis.fetch = async () => new Response("unavailable", { status: 503 });
  await workerScope.onmessage({ data: { id: "failed", root: "https://fixture.invalid/data/", filters: { keyword: "音楽" } } });
  assert.equal(messages.length, 1);
  assert.equal(messages[0].id, "failed");
  assert.match(messages[0].error, /搜索资料暂时无法载入/);

  messages.length = 0;
  let pendingSignal;
  globalThis.fetch = (_url, { signal }) => new Promise((_resolve, reject) => {
    pendingSignal = signal;
    signal.addEventListener("abort", () => reject(new DOMException("cancelled", "AbortError")), { once: true });
  });
  const pending = workerScope.onmessage({ data: { id: "pending", root: "https://fixture.invalid/data/", filters: { keyword: "音楽" } } });
  assert.ok(pendingSignal);
  await workerScope.onmessage({ data: { id: "pending", cancel: true } });
  assert.equal(pendingSignal.aborted, true);
  await pending;
  assert.deepEqual(messages, [], "A cancelled search must not send a stale result or error");
  console.log("Dedicated search Worker success, failure and cancellation checks PASS");
} finally {
  globalThis.fetch = originalFetch;
  if (originalSelf) Object.defineProperty(globalThis, "self", originalSelf);
  else delete globalThis.self;
}
