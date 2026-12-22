/**
 * Mobile auth store — Zustand. Logic mirrors packages/core/auth/store.ts:
 *   - Token written ONLY on successful verifyCode
 *   - 401 → clear token; non-401 (5xx / network blip) → preserve token so
 *     the next launch can retry
 *   - logout = clear token + clear in-memory user + setToken(null)
 *
 * NOT shared with web/desktop.
 * Storage backend is expo-secure-store (mobile only); web uses HttpOnly
 * cookies, desktop uses localStorage via StorageAdapter.
 */
import { create } from "zustand";
import type { User } from "@multica/core/types";
import { api, ApiError } from "./api";
import { queryClient } from "./query-client";
import {
  clearToken,
  getServerUrl,
  getToken,
  setServerUrl,
  setToken,
} from "./secure-storage";
import { normalizeServerUrl, useServerUrlStore } from "./server-url-store";
import { invalidateSessionEpoch } from "./session-epoch";
import { useWorkspaceStore } from "./workspace-store";

export interface ConnectWithQRParams {
  apiUrl: string;
  code: string;
  workspaceSlug?: string | null;
}

interface AuthState {
  user: User | null;
  isLoading: boolean;
  initialize: () => Promise<void>;
  sendCode: (email: string) => Promise<void>;
  verifyCode: (email: string, code: string) => Promise<User>;
  connectWithQR: (
    params: ConnectWithQRParams,
  ) => Promise<{ user: User; targetSlug: string | null }>;
  logout: () => Promise<void>;
  /** Overwrite the in-memory user — call after PATCH /api/me so name/avatar
   *  edits land without a refetch. Server response is the source of truth. */
  setUser: (user: User) => void;
}

export const useAuthStore = create<AuthState>((set) => ({
  user: null,
  isLoading: true,

  initialize: async () => {
    // Restore any QR-configured server URL first so the initial getMe() probe
    // talks to the right backend.
    const savedServerUrl = await getServerUrl();
    if (savedServerUrl) {
      useServerUrlStore.getState().setCustomUrl(savedServerUrl);
    }

    // Restore the persisted workspace slug alongside the auth token so the
    // entry redirect (app/index.tsx) can route directly to the last-used
    // workspace without flashing /select-workspace.
    await useWorkspaceStore.getState().restoreSlug();

    const token = await getToken();
    if (!token) {
      set({ isLoading: false });
      return;
    }
    api.setToken(token);
    try {
      const user = await api.getMe();
      set({ user, isLoading: false });
    } catch (err) {
      // Only clear token on a genuine 401. Network blips / 5xx keep the
      // token so the next launch (or a manual refresh) can retry.
      if (err instanceof ApiError && err.status === 401) {
        // Synchronous first, before the awaited delete: anything already
        // in flight has to learn the credential is dead now, not once the
        // Keychain write lands.
        invalidateSessionEpoch();
        await clearToken();
        api.setToken(null);
      }
      set({ user: null, isLoading: false });
    }
  },

  sendCode: async (email) => {
    await api.sendCode(email);
  },

  verifyCode: async (email, code) => {
    const { token, user } = await api.verifyCode(email, code);
    // Signing in replaces the credential just as decisively as signing out:
    // a renewal still in flight for the previous account must not write its
    // result over this one.
    invalidateSessionEpoch();
    await setToken(token);
    api.setToken(token);
    set({ user });
    return user;
  },

  connectWithQR: async ({ apiUrl, code, workspaceSlug }) => {
    const normalizedUrl = normalizeServerUrl(apiUrl);
    if (!normalizedUrl) {
      throw new ApiError("Invalid server URL", 400);
    }

    // Exchange against the target server first so a failed or expired scan
    // never clobbers the existing server URL or session.
    const { token, user } = await api.exchangeMobileQR(normalizedUrl, code);

    invalidateSessionEpoch();
    await setServerUrl(normalizedUrl);
    useServerUrlStore.getState().setCustomUrl(normalizedUrl);
    await setToken(token);
    api.setToken(token);
    queryClient.clear();

    let targetSlug: string | null = null;
    try {
      const workspaces = await api.listWorkspaces();
      const preferred = workspaceSlug
        ? workspaces.find((ws) => ws.slug === workspaceSlug)
        : undefined;
      const picked = preferred ?? (workspaces.length === 1 ? workspaces[0] : undefined);
      if (picked) {
        await useWorkspaceStore.getState().setCurrentWorkspace(picked.id, picked.slug);
        targetSlug = picked.slug;
      } else {
        await useWorkspaceStore.getState().clear();
      }
    } catch {
      await useWorkspaceStore.getState().clear();
    }

    set({ user, isLoading: false });
    return { user, targetSlug };
  },

  logout: async () => {
    // First statement in the function, before any await. The Keychain delete
    // below is async, so until it lands a concurrent read still returns the
    // token being removed — the epoch is what makes this instant.
    invalidateSessionEpoch();
    await clearToken();
    api.setToken(null);
    set({ user: null });
  },

  setUser: (user) => set({ user }),
}));
