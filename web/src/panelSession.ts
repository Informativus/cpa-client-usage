// CPAMC's documented trusted-resource mode reuses its existing saved login.
// This module never writes a credential or reads legacy retired login formats.
export function readSavedPanelLogin(
  storage: Pick<Storage, "getItem">,
  host: string,
  expectedBase: string,
): { key: string; apiBase: string } | null {
  try {
    if (storage.getItem("isLoggedIn") !== "true") return null;
    const raw = storage.getItem("cli-proxy-auth");
    if (!raw?.startsWith("enc::v2::") || raw.length > 65536) return null;
    const salt = new TextEncoder().encode(
      "cli-proxy-api-webui::secure-storage|" + host,
    );
    const bytes = Uint8Array.from(atob(raw.slice(9)), (c) => c.charCodeAt(0));
    for (let i = 0; i < bytes.length; i++) bytes[i] ^= salt[i % salt.length];
    const data: unknown = JSON.parse(new TextDecoder().decode(bytes));
    if (!data || typeof data !== "object" || !("state" in data)) return null;
    const state = data.state;
    if (!state || typeof state !== "object") return null;
    if (!("rememberPassword" in state) || state.rememberPassword !== true)
      return null;
    if (!("apiBase" in state) || typeof state.apiBase !== "string") return null;
    if (!("managementKey" in state) || typeof state.managementKey !== "string")
      return null;
    const normalize = (value: string) => {
      const url = new URL(
        value.replace(/\/+$/, "").replace(/\/v8\/management$/i, ""),
      );
      if (
        !["http:", "https:"].includes(url.protocol) ||
        url.username ||
        url.password ||
        url.search ||
        url.hash
      )
        return "";
      return url.origin + url.pathname.replace(/\/+$/, "");
    };
    if (
      !normalize(expectedBase) ||
      normalize(state.apiBase) !== normalize(expectedBase)
    )
      return null;
    const key = state.managementKey.trim();
    return key && key.length <= 16384 && !/[\r\n]/.test(key)
      ? {
          key,
          apiBase: state.apiBase
            .replace(/\/+$/, "")
            .replace(/\/v8\/management$/i, ""),
        }
      : null;
  } catch {
    return null;
  }
}
