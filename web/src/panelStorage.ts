// CPAMC mounted below a path (for example /fd/) prefixes its browser storage
// keys with that path, so several panels can share one origin.
export function panelStorageKey(key: string, panelPath: string): string {
  const path = panelPath.replace(/\/[^/]*\.html?$/i, "").replace(/\/+$/, "");
  return path ? `cpa:panel:${encodeURIComponent(path)}:${key}` : key;
}

// CPAMC obfuscates saved values with a salt. v1 (older panels) also mixes in
// the browser's user agent; v2 uses the host only.
export function decodePanelValue(
  raw: string,
  host: string,
  userAgent: string,
): unknown {
  const v1 = raw.startsWith("enc::v1::");
  if (!v1 && !raw.startsWith("enc::v2::"))
    throw new Error("unsupported panel storage format");
  const salt = new TextEncoder().encode(
    "cli-proxy-api-webui::secure-storage|" + host + (v1 ? "|" + userAgent : ""),
  );
  const bytes = Uint8Array.from(atob(raw.slice(9)), (c) => c.charCodeAt(0));
  for (let i = 0; i < bytes.length; i++) bytes[i] ^= salt[i % salt.length];
  return JSON.parse(new TextDecoder().decode(bytes));
}
