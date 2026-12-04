// Auth state of the TonkaGo-Studio: the current user, the CSRF token of
// the session and the actions around login/logout. The CSRF token must be
// refreshed from auth/me after backend session changes.
import { create } from "zustand";

import * as api from "../../api/endpoints";
import type { User } from "../../api/types";

interface AuthState {
  user: User | null;
  csrfToken: string | null;
  ready: boolean; // false until the first auth/me resolved
  login: (username: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
}

export const useAuthStore = create<AuthState>((set, get) => ({
  user: null,
  csrfToken: null,
  ready: false,

  login: async (username, password) => {
    const session = await api.login(username, password);
    set({ user: session.user, csrfToken: session.csrf_token, ready: true });
  },

  logout: async () => {
    const token = get().csrfToken;
    set({ user: null, csrfToken: null, ready: true });
    if (token) {
      try {
        await api.logout(token);
      } catch {
        // The session is already gone server-side; nothing to recover.
      }
    }
  },

  refresh: async () => {
    try {
      const session = await api.me();
      set({ user: session.user, csrfToken: session.csrf_token, ready: true });
    } catch {
      set({ user: null, csrfToken: null, ready: true });
    }
  },
}));

// Re-read the CSRF token when a request was rejected with 401 but a
// session still exists (token rotation safety net).
export function csrfToken(): string | null {
  return useAuthStore.getState().csrfToken;
}
