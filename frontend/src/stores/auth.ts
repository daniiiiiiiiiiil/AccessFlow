import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import type { User } from "@/types";

interface AuthState {
  token: string | null;
  user: User | null;
  expiresAt: string | null;
  setSession: (session: { token: string; user: User; expiresAt: string }) => void;
  clear: () => void;
  isExpired: () => boolean;
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      token: null,
      user: null,
      expiresAt: null,
      setSession: ({ token, user, expiresAt }) => set({ token, user, expiresAt }),
      clear: () => set({ token: null, user: null, expiresAt: null }),
      isExpired: () => {
        const expiresAt = get().expiresAt;
        if (!expiresAt) return true;
        return new Date(expiresAt).getTime() <= Date.now();
      },
    }),
    {
      name: "accessflow-session",
      storage: createJSONStorage(() => sessionStorage),
      partialize: (state) => ({ token: state.token, user: state.user, expiresAt: state.expiresAt }),
    },
  ),
);
