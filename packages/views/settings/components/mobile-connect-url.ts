import type { MobileQRSession } from "@multica/core/api";

/**
 * Normalize a backend base URL for mobile clients: enforce http(s), strip
 * query/hash, remove trailing slashes, and strip a trailing `/api` segment so
 * mobile never constructs `/api/api/**`.
 */
export function normalizeMobileServerUrl(raw: string | null | undefined): string {
  const trimmed = raw?.trim();
  if (!trimmed) return "";
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    const pathname = parsed.pathname.replace(/\/+$/, "");
    if (pathname.endsWith("/api")) {
      parsed.pathname = pathname.slice(0, -"/api".length);
    }
    parsed.search = "";
    parsed.hash = "";
    return parsed.toString().replace(/\/+$/, "");
  } catch {
    return "";
  }
}

export function isLoopbackServerUrl(raw: string | null | undefined): boolean {
  const normalized = normalizeMobileServerUrl(raw);
  if (!normalized) return false;
  try {
    const { hostname } = new URL(normalized);
    const host = hostname.toLowerCase();
    return host === "localhost" || host === "127.0.0.1" || host === "[::1]" || host === "::1";
  } catch {
    return false;
  }
}

export interface ResolveMobileServerUrlInput {
  apiBaseUrl?: string | null;
  windowOrigin?: string | null;
  session?: Pick<MobileQRSession, "public_url" | "lan_urls"> | null;
}

/**
 * Pick the most likely phone-reachable backend URL:
 * 1. Explicit non-loopback `apiBaseUrl` (e.g. Desktop connected to a remote server)
 * 2. Server-configured non-loopback `public_url` (`MULTICA_PUBLIC_URL`)
 * 3. Non-loopback `windowOrigin` (e.g. reverse-proxied self-hosted web)
 * 4. First server-detected `lan_urls` entry (fixes `localhost:3000` / `localhost:8080` dev)
 * 5. Fallback to normalized `apiBaseUrl` or `windowOrigin`
 */
export function resolveDefaultMobileServerUrl({
  apiBaseUrl,
  windowOrigin,
  session,
}: ResolveMobileServerUrlInput): string {
  const cleanApi = normalizeMobileServerUrl(apiBaseUrl);
  if (cleanApi && !isLoopbackServerUrl(cleanApi)) return cleanApi;

  const cleanPublic = normalizeMobileServerUrl(session?.public_url);
  if (cleanPublic && !isLoopbackServerUrl(cleanPublic)) return cleanPublic;

  const cleanOrigin = normalizeMobileServerUrl(windowOrigin);
  if (cleanOrigin && !isLoopbackServerUrl(cleanOrigin)) return cleanOrigin;

  const firstLan = (session?.lan_urls ?? [])
    .map((url) => normalizeMobileServerUrl(url))
    .find((url) => url.length > 0);
  if (firstLan) return firstLan;

  return cleanApi || cleanOrigin;
}

/**
 * Collect unique normalized candidate URLs for quick-pick chips in the dialog.
 */
export function collectMobileServerUrlCandidates({
  apiBaseUrl,
  windowOrigin,
  session,
}: ResolveMobileServerUrlInput): string[] {
  const rawList = [
    apiBaseUrl,
    session?.public_url,
    windowOrigin,
    ...(session?.lan_urls ?? []),
  ];
  const seen = new Set<string>();
  const result: string[] = [];
  for (const item of rawList) {
    const normalized = normalizeMobileServerUrl(item);
    if (!normalized || isLoopbackServerUrl(normalized) || seen.has(normalized)) continue;
    seen.add(normalized);
    result.push(normalized);
  }
  return result;
}

export function buildMobileConnectDeepLink(params: {
  serverUrl: string;
  code: string;
  workspaceSlug?: string | null;
}): string {
  const normalizedUrl = normalizeMobileServerUrl(params.serverUrl);
  const code = params.code.trim();
  if (!normalizedUrl || !code) return "";
  const query = new URLSearchParams();
  query.set("api", normalizedUrl);
  query.set("code", code);
  const slug = params.workspaceSlug?.trim();
  if (slug) query.set("ws", slug);
  return `multica://auth/connect?${query.toString()}`;
}
