import { create } from "zustand";

/**
 * Normalize a backend base URL: enforce http(s), strip query/hash, remove
 * trailing slashes, and drop a trailing `/api` path segment.
 */
export function normalizeServerUrl(raw: string | null | undefined): string {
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

interface ServerUrlState {
  customUrl: string | null;
  setCustomUrl: (url: string | null) => void;
}

export const useServerUrlStore = create<ServerUrlState>((set) => ({
  customUrl: null,
  setCustomUrl: (url) => {
    const normalized = url ? normalizeServerUrl(url) : "";
    set({ customUrl: normalized || null });
  },
}));

/**
 * Returns the active API base URL: runtime QR override if set, otherwise the
 * build-time `EXPO_PUBLIC_API_URL` default.
 */
export function getActiveServerUrl(): string {
  const custom = useServerUrlStore.getState().customUrl;
  if (custom) return custom;
  return normalizeServerUrl(process.env.EXPO_PUBLIC_API_URL);
}

export function useActiveServerUrl(): string {
  const custom = useServerUrlStore((s) => s.customUrl);
  return custom || normalizeServerUrl(process.env.EXPO_PUBLIC_API_URL);
}
