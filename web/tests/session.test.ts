import test from "node:test";
import assert from "node:assert/strict";

// Only the already-authenticated parent can answer. No browser credentials exist
// in this fixture, including the panel's optional persistent login storage.
test("plugin uses the live parent session and stops on logout", async () => {
  const origin = "https://panel.example";
  const requests: { data: Record<string, unknown>; origin: string }[] = [];
  const parent = {
    location: { origin },
    postMessage: (data: Record<string, unknown>, origin: string) =>
      requests.push({ data, origin }),
  };
  const frame = Object.assign(new EventTarget(), {
    parent,
    __CPA_USAGE__: {
      api: "/v0/management/plugins/client-usage",
      timezone: "UTC",
      version: "test",
    },
  });
  Object.defineProperty(globalThis, "window", {
    value: frame,
    configurable: true,
  });
  const { initBridge, request, syncKeys, hasBridge, APIError } =
    await import("../src/api");
  let contexts = 0,
    logouts = 0;
  const stop = initBridge(
    () => contexts++,
    () => logouts++,
    () => {},
  );
  const send = (
    data: Record<string, unknown>,
    source: unknown = parent,
    from = origin,
  ) => {
    frame.dispatchEvent(
      Object.assign(new Event("message"), {
        data: { channel: "cpa-client-usage", version: 1, ...data },
        source,
        origin: from,
      }),
    );
  };
  assert.equal(requests.length, 1);
  assert.equal(requests[0].data.type, "hello");
  await assert.rejects(
    request("report"),
    (e: Error) => e instanceof APIError && e.status === 401,
  );
  send({ type: "context" }, {}, origin);
  send({ type: "context" }, parent, "https://untrusted.example");
  assert.equal(contexts, 0);
  assert.equal(hasBridge(), false);

  send({ type: "context" });
  assert.equal(contexts, 1);
  const report = request<{ total: number }>("report?start=2026-12-08");
  const outgoing = requests.at(-1)!;
  assert.equal(outgoing.origin, origin);
  assert.equal(outgoing.data.path, "report?start=2026-12-08");
  assert.equal(
    Object.keys(outgoing.data).some((k) => /key|token|auth/i.test(k)),
    false,
  );
  send(
    { id: outgoing.data.id, ok: true, body: { total: -1 } },
    parent,
    "https://untrusted.example",
  );
  send({ id: outgoing.data.id, ok: true, body: { total: 790 } });
  assert.deepEqual(await report, { total: 790 });

  const controller = new AbortController();
  const cancelled = request("events", "GET", undefined, controller.signal);
  controller.abort();
  await assert.rejects(cancelled, { name: "AbortError" });

  const sync = syncKeys();
  assert.deepEqual(requests.at(-1)!.data.body, { from_panel: true });
  const rejected = assert.rejects(sync, /连接已改变/);
  send({ type: "disconnect" });
  await rejected;
  assert.equal(logouts, 1);
  assert.equal(hasBridge(), false);
  await assert.rejects(
    request("report"),
    (e: Error) => e instanceof APIError && e.status === 401,
  );
  stop();
  // A separately opened/saved document cannot grant itself a parent session.
  Object.defineProperty(frame, "parent", { value: frame });
  const standaloneStop = initBridge(
    () => contexts++,
    () => {},
    () => {},
  );
  send({ type: "context" }, frame);
  assert.equal(contexts, 1);
  assert.equal(hasBridge(), false);
  standaloneStop();
});
