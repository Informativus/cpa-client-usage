export type Totals = {
  calls: number;
  failures: number;
  input: number;
  output: number;
  reasoning: number;
  cache_read: number;
  cache_write: number;
  total: number;
  missing_usage: number;
  incomplete_usage: number;
  uncertain_cache_read: number;
  avg_latency_ms: number | null;
  avg_ttft_ms: number | null;
};
export type Group = Totals & {
  id: string;
  name: string;
  masked?: string;
  native: boolean;
  configured: boolean;
  last_used?: string;
};
export type Dimension = "clients" | "providers" | "models" | "accounts";
export type Bucket = {
  at: string;
  Calls: number;
  Failed: number;
  Input: number;
  Output: number;
  Reasoning: number;
  CacheRead: number;
  Total: number;
};
export type Report = {
  totals: Totals;
  trend: Bucket[];
  clients: Group[];
  providers: Group[];
  models: Group[];
  accounts: Group[];
  options: Record<Dimension, Group[]>;
  health: Health;
  timezone: string;
};
export type Health = {
  version: string;
  ingest_errors_since_start: number;
  committed_since_start: number;
  duplicates_since_start: number;
  opened_at: string;
  timezone?: string;
  retention_days?: number;
  retention_errors_since_start?: number;
};
export type UsageEvent = {
  id: string;
  time: string;
  client_id: string;
  client: string;
  masked: string;
  provider: string;
  model: string;
  alias: string;
  response_model: string;
  account: string;
  failed: boolean;
  status: number;
  generate: boolean;
  stream: boolean;
  latency_ms: number;
  ttft_ms: number;
  Input: number;
  Output: number;
  Reasoning: number;
  CacheRead: number;
  CacheWrite: number;
  Total: number;
  missing_usage: boolean;
  incomplete_usage: boolean;
  uncertain_cache_read: boolean;
};
export type EventPage = {
  items: UsageEvent[];
  total: number;
  offset: number;
  limit: number;
};
export type Filters = {
  start: string;
  end: string;
  timezone: string;
  client: string;
  provider: string;
  model: string;
  account: string;
  status: string;
  failure_bucket: string;
  kind: string;
};
export type Boot = { api: string; timezone: string; version: string };
declare global {
  interface Window {
    __CPA_USAGE__: Boot;
  }
}
export const boot = window.__CPA_USAGE__;
export class APIError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message);
  }
}

type BridgeReply = {
  channel: "cpa-client-usage";
  version: 1;
  id: string;
  ok: boolean;
  body?: unknown;
  status?: number;
  error?: string;
};
let bridge = false;
let serial = 0;
const waiting = new Map<
  string,
  {
    resolve: (v: unknown) => void;
    reject: (e: Error) => void;
    cleanup: () => void;
  }
>();
const parentOrigin = (() => {
  try {
    return window.parent.location.origin;
  } catch {
    try {
      return new URL(document.referrer).origin;
    } catch {
      return location.origin;
    }
  }
})();
export function resetBridge() {
  bridge = false;
  for (const p of waiting.values()) {
    p.cleanup();
    p.reject(new Error("面板连接已改变"));
  }
  waiting.clear();
}
export function initBridge(
  onContext: (v: { theme?: string; language?: string }) => void,
  onLogout: () => void,
  onRefresh: () => void,
) {
  const listener = (e: MessageEvent) => {
    if (
      window.parent === window ||
      e.source !== window.parent ||
      e.origin !== parentOrigin
    )
      return;
    const v = e.data;
    if (!v || v.channel !== "cpa-client-usage" || v.version !== 1) return;
    if (v.type === "context") {
      bridge = true;
      onContext(v);
      return;
    }
    if (v.type === "refresh" && bridge) {
      onRefresh();
      return;
    }
    if (v.type === "disconnect") {
      resetBridge();
      onLogout();
      return;
    }
    const msg = v as BridgeReply,
      p = waiting.get(msg.id);
    if (!p) return;
    waiting.delete(msg.id);
    p.cleanup();
    if (msg.ok) p.resolve(msg.body);
    else p.reject(new APIError(msg.error || "面板请求失败", msg.status || 500));
  };
  window.addEventListener("message", listener);
  if (window.parent !== window)
    window.parent.postMessage(
      { channel: "cpa-client-usage", version: 1, type: "hello" },
      parentOrigin,
    );
  return () => {
    window.removeEventListener("message", listener);
    resetBridge();
  };
}
export function hasBridge() {
  return bridge;
}
export function bridgeRequest<T>(
  path: string,
  method = "GET",
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  if (!bridge)
    return Promise.reject(
      new APIError("请从已登录的 CPA 管理面板打开用量统计", 401),
    );
  if (signal?.aborted) return Promise.reject(signal.reason);
  const id = String(++serial);
  return new Promise((resolve, reject) => {
    const cancel = () => {
      waiting.delete(id);
      cleanup();
      reject(signal?.reason);
    };
    const timer = setTimeout(() => {
      waiting.delete(id);
      cleanup();
      reject(new Error("面板请求超时，请刷新页面"));
    }, 15000);
    const cleanup = () => {
      clearTimeout(timer);
      signal?.removeEventListener("abort", cancel);
    };
    signal?.addEventListener("abort", cancel, { once: true });
    waiting.set(id, { resolve: (v) => resolve(v as T), reject, cleanup });
    window.parent.postMessage(
      {
        channel: "cpa-client-usage",
        version: 1,
        type: "request",
        id,
        path,
        method,
        body,
      },
      parentOrigin,
    );
  });
}
// All data requests belong to the parent CPA session. The iframe never holds a key.
export function request<T>(
  path: string,
  method = "GET",
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  return bridgeRequest<T>(path, method, body, signal);
}
export function query(f: Filters) {
  return new URLSearchParams(
    Object.entries(f).filter(([, v]) => v !== ""),
  ).toString();
}
export function number(n: number) {
  return new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 0 }).format(n);
}
export function compact(n: number) {
  if (n >= 1e9) return (n / 1e9).toFixed(2) + "B";
  if (n >= 1e6) return (n / 1e6).toFixed(2) + "M";
  if (n >= 1e3) return (n / 1e3).toFixed(1) + "K";
  return number(n);
}
export function dateInZone(date: Date, timezone: string) {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: timezone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date);
}
export function daysBefore(day: string, n: number) {
  const d = new Date(day + "T12:00:00Z");
  d.setUTCDate(d.getUTCDate() - n);
  return d.toISOString().slice(0, 10);
}

export function syncKeys() {
  return bridgeRequest("keys/sync", "POST", { from_panel: true });
}

export async function downloadCSV(filters: Filters) {
  const csv = await bridgeRequest<string>("export?" + query(filters));
  const blob = new Blob([csv], { type: "text/csv;charset=utf-8" }),
    url = URL.createObjectURL(blob),
    a = document.createElement("a");
  a.href = url;
  a.download = "client-usage-" + filters.start + "_" + filters.end + ".csv";
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
