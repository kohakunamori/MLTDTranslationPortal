import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { createImageSubmissionUi } from "../src/lib/image-submission-ui.ts";

const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aGNcAAAAASUVORK5CYII=", "base64");
const digest = createHash("sha256").update(png).digest("hex");
const originals = new Map(["document", "HTMLElement", "createImageBitmap", "fetch"].map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));
const sha = (n) => String(n).repeat(40);
const deferred = () => {
  let resolve, reject;
  const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
};
async function bounded(promise) {
  let timer;
  try {
    return await Promise.race([promise, new Promise((_yes, no) => {
      timer = setTimeout(() => no(new Error("UI fixture did not reach its expected request")), 5000);
    })]);
  } finally { clearTimeout(timer); }
}
class Control {
  value = "";
  disabled = false;
  hidden = true;
  textContent = "";
  handlers = new Map();
  addEventListener(name, handler) { this.handlers.set(name, handler); }
  focus() {}
  getContext() { return { drawImage() {} }; }
}

function harness() {
  let mounted = true;
  let controls = new Map();
  let api;
  const toasts = [];
  let refreshes = 0;
  const image = { task_id: "sample.unity3d:complete-123", kind: "source_complete_image",
    width: 1, height: 1, image_layout: "complete", original_sha256: digest,
    original_url: "media/original/source.png", status: "original_only" };
  const state = { images: { reviewBusy: false, data: { tasks: [image] }, reviewUndo: null, reviewMessage: "" },
    portal: { sources: { assets: { repo: "fixture/assets", ref: "main" } } } };
  const control = (id) => {
    assert.equal(mounted, true, "a disposed request must not look up detached DOM controls");
    if (!controls.has(id)) controls.set(id, new Control());
    return controls.get(id);
  };
  globalThis.document = { activeElement: null, createElement: () => new Control(), querySelectorAll: () => [] };
  globalThis.HTMLElement = Control;
  globalThis.createImageBitmap = async () => ({ width: 1, height: 1, close() {} });
  const ui = createImageSubmissionUi({ $: control, el: (_tag, attributes) => attributes, state,
    getToken: () => "fixture-token", toast: (...args) => toasts.push(args),
    loadDisplayImage: async (canvas) => Object.assign(canvas, { width: 1, height: 1 }),
    refresh: async () => { refreshes++; }, onOpen() {} });
  async function begin() {
    mounted = true;
    controls = new Map();
    const started = deferred(), reply = deferred();
    api = { started, reply, calls: [] };
    globalThis.fetch = async (url, init = {}) => {
      assert.equal(new URL(url).hostname, "api.github.com");
      assert.equal(init.headers.Authorization, "Bearer fixture-token");
      assert.ok(!url.includes("fixture-token"));
      api.calls.push(url);
      if (url.includes("/git/ref/")) return Response.json({ object: { sha: sha(1) } });
      if (url.endsWith("/git/commits/"+sha(1))) return Response.json({ tree: { sha: sha(2) } });
      if (url.includes("/contents/")) return new Response("", { status: 404 });
      if (url.endsWith("/git/blobs")) return Response.json({ sha: sha(3) });
      if (url.endsWith("/git/trees")) {
        const body = JSON.parse(init.body);
        assert.equal(body.tree.length, 2, "the actual writer publishes PNG and manifest in one tree");
        assert.equal(JSON.parse(body.tree[1].content).submissions[image.task_id].candidate_sha256, digest);
        return Response.json({ sha: sha(4) });
      }
      if (url.endsWith("/git/commits")) return Response.json({ sha: sha(5) });
      if (url.includes("/git/refs/")) { started.resolve(); return reply.promise; }
      assert.fail("unexpected fixture request "+url);
    };
    ui.bind();
    const button = ui.button(image);
    assert.ok(button);
    await button.onclick();
    control("image-submit-file").files = [new Blob([png], { type: "image/png" })];
    await control("image-submit-file").handlers.get("change")();
    assert.equal(control("image-submit-save").disabled, false);
    const completion = control("image-submit-form").handlers.get("submit")({ preventDefault() {} });
    await bounded(started.promise);
    assert.equal(state.images.reviewBusy, true);
    return { completion, reply, modal: control("image-submit-modal") };
  }
  return { ui, state, image, toasts, begin, unmount() { mounted = false; },
    get refreshes() { return refreshes; } };
}
try {
  const normal = harness();
  const save = await normal.begin();
  save.reply.resolve(Response.json({ object: { sha: sha(5) } }));
  await bounded(save.completion);
  assert.equal(normal.state.images.reviewBusy, false, "normal success must release submission busy state");
  assert.equal(normal.toasts.length, 1);
  assert.equal(normal.refreshes, 1);
  assert.equal(save.modal.hidden, true);
  assert.ok(normal.image.submission);
  assert.match(normal.state.images.reviewMessage, /55555555/);

  const disposed = harness();
  const stale = await disposed.begin();
  disposed.ui.dispose();
  disposed.unmount();
  stale.reply.resolve(Response.json({ object: { sha: sha(5) } }));
  await bounded(stale.completion);
  assert.equal(disposed.state.images.reviewBusy, false);
  assert.deepEqual(disposed.toasts, []);
  assert.equal(disposed.refreshes, 0);
  assert.equal(disposed.state.images.reviewMessage, "");
  assert.equal(disposed.image.submission, undefined, "a stale completion must not mutate the new UI state");
  const remounted = await disposed.begin();
  remounted.reply.resolve(Response.json({ object: { sha: sha(5) } }));
  await bounded(remounted.completion);
  assert.equal(disposed.toasts.length, 1, "the same controller must work after remount");
  assert.equal(disposed.refreshes, 1);
  assert.equal(disposed.state.images.reviewBusy, false);

  const failed = harness();
  const oldFailure = await failed.begin();
  failed.ui.dispose();
  failed.unmount();
  oldFailure.reply.reject(new Error("fixture connection failed"));
  await bounded(oldFailure.completion);
  assert.deepEqual(failed.toasts, []);
  assert.equal(failed.refreshes, 0);
  assert.equal(failed.state.images.reviewBusy, false);
  console.log("Image submission UI success, disposed success/failure and remount checks PASS");
} finally {
  for (const [name, descriptor] of originals) {
    if (descriptor) Object.defineProperty(globalThis, name, descriptor);
    else delete globalThis[name];
  }
}
