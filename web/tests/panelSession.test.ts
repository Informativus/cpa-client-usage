import test from "node:test";
import assert from "node:assert/strict";
import { readSavedPanelLogin } from "../src/panelSession";

function readSavedPanelKey(...args: Parameters<typeof readSavedPanelLogin>) {
  return readSavedPanelLogin(...args)?.key ?? null;
}
const base = "https://cpa.example:8317";
function fixture(
  state: Record<string, unknown>,
  loggedIn = "true",
  host = "cpa.example:8317",
) {
  const data = new TextEncoder().encode(JSON.stringify({ state, version: 0 }));
  const salt = new TextEncoder().encode(
    "cli-proxy-api-webui::secure-storage|" + host,
  );
  for (let i = 0; i < data.length; i++) data[i] ^= salt[i % salt.length];
  const auth = "enc::v2::" + btoa(String.fromCharCode(...data));
  return {
    getItem: (name: string) =>
      name === "isLoggedIn"
        ? loggedIn
        : name === "cli-proxy-auth"
          ? auth
          : null,
  };
}
const saved = {
  apiBase: base,
  managementKey: "synthetic-panel-key",
  rememberPassword: true,
};
test("uses the current official CPAMC remembered login without storing another password", () => {
  assert.equal(
    readSavedPanelKey(fixture(saved), "cpa.example:8317", base),
    "synthetic-panel-key",
  );
  assert.equal(
    readSavedPanelKey(
      fixture({ ...saved, apiBase: base + "/v8/management/" }),
      "cpa.example:8317",
      base,
    ),
    "synthetic-panel-key",
  );
});
test("logout, unremembered login, wrong connection and retired formats cannot authorize", () => {
  assert.equal(
    readSavedPanelKey(fixture(saved, "false"), "cpa.example:8317", base),
    null,
  );
  for (const state of [
    { ...saved, rememberPassword: false },
    { apiBase: base, rememberPassword: true },
    { ...saved, apiBase: "https://other.example" },
    { ...saved, apiBase: base + "/other" },
    { ...saved, managementKey: "bad\r\nheader" },
  ])
    assert.equal(
      readSavedPanelKey(fixture(state), "cpa.example:8317", base),
      null,
    );
  assert.equal(readSavedPanelKey(fixture(saved), "wrong.example", base), null);
  for (const value of [
    "",
    "enc::v1::retired",
    JSON.stringify({ state: saved }),
    "enc::v2::invalid",
  ])
    assert.equal(
      readSavedPanelKey(
        { getItem: (name) => (name === "isLoggedIn" ? "true" : value) },
        "cpa.example:8317",
        base,
      ),
      null,
    );
  assert.equal(
    readSavedPanelKey(
      {
        getItem: () => {
          throw new Error("Storage blocked");
        },
      },
      "cpa.example:8317",
      base,
    ),
    null,
  );
});
test("requests stop when the parent logs out and late responses cannot restore old data", async () => {
  let storage = fixture(saved);
  let exiting = false;
  const location = {
    origin: base,
    host: "cpa.example:8317",
    href: base + "/v0/resource/plugins/client-usage/dashboard",
    hash: "",
  };
  const parent = {
    location: { ...location, hash: "#/plugin-pages/client-usage/0" },
    get localStorage() {
      return storage;
    },
  };
  const frame = {
    parent,
    frameElement: { closest: () => (exiting ? {} : null) },
    __CPA_USAGE__: {
      api: "/v0/management/plugins/client-usage",
      timezone: "UTC",
      version: "test",
    },
  };
  Object.defineProperty(globalThis, "window", {
    value: frame,
    configurable: true,
  });
  Object.defineProperty(globalThis, "location", {
    value: location,
    configurable: true,
  });
  const {
    panelSessionKey,
    hasExitingPanelSession,
    request,
    clearStatistics,
    fillMissingKeyNames,
    APIError,
  } = await import("../src/api");
  let calls = 0;
  let finish: (r: Response) => void = () => {};
  Object.defineProperty(globalThis, "fetch", {
    value: () => {
      calls++;
      return new Promise<Response>((r) => {
        finish = r;
      });
    },
    configurable: true,
  });
  assert.equal(panelSessionKey(), "synthetic-panel-key");
  assert.equal(
    await fillMissingKeyNames(
      "synthetic-panel-key",
      new AbortController().signal,
    ),
    false,
  );
  assert.equal(calls, 0);
  const pending = request("synthetic-panel-key", "report");
  storage = fixture(saved, "false");
  finish(new Response(JSON.stringify({ total: 790 }), { status: 200 }));
  await assert.rejects(
    pending,
    (e: Error) => e instanceof APIError && e.status === 401,
  );
  await assert.rejects(
    request("synthetic-panel-key", "report"),
    (e: Error) => e instanceof APIError && e.status === 401,
  );
  assert.equal(calls, 1);
  storage = fixture(saved);
  const navigating = request("synthetic-panel-key", "report");
  parent.location.hash = "#/dashboard";
  exiting = true;
  assert.equal(panelSessionKey(), null);
  assert.equal(hasExitingPanelSession("synthetic-panel-key"), true);
  finish(new Response(JSON.stringify({ total: 800 }), { status: 200 }));
  await assert.rejects(navigating, { name: "AbortError" });
  await assert.rejects(request("synthetic-panel-key", "report"), {
    name: "AbortError",
  });
  assert.equal(calls, 2);
  storage = fixture(saved, "false");
  assert.equal(hasExitingPanelSession("synthetic-panel-key"), false);
  await assert.rejects(
    request("synthetic-panel-key", "report"),
    (e: Error) => e instanceof APIError && e.status === 401,
  );
  exiting = false;
  storage = fixture(saved);
  parent.location.hash = "#/login";
  assert.equal(panelSessionKey(), null);
  parent.location.hash = "#/plugin-pages/client-usage/0";
  Object.defineProperty(frame, "parent", { value: frame });
  assert.equal(panelSessionKey(), null);
  await assert.rejects(
    clearStatistics(),
    (e: Error) => e instanceof APIError && e.status === 403,
  );
  assert.equal(calls, 2);
});
