import { create } from "zustand";

import * as api from "../lib/api";
import type { User } from "../types";

interface AuthState {
  user: User | null;
  token: string | null;
  hydrated: boolean;
  busy: boolean;
  hydrate: () => Promise<void>;
  login: (email: string, password: string) => Promise<void>;
  register: (username: string, email: string, password: string) => Promise<void>;
  setup: (username: string, email: string, password: string) => Promise<void>;
  acceptToken: (token: string) => Promise<User>;
  logout: () => void;
}

function storedToken(): string | null {
  return window.localStorage.getItem(api.TOKEN_STORAGE_KEY);
}

export const useAuthStore = create<AuthState>((set, get) => ({
  user: null,
  token: storedToken(),
  hydrated: false,
  busy: false,

  hydrate: async () => {
    const token = get().token;
    if (!token) {
      set({ hydrated: true });
      return;
    }
    try {
      const user = await api.fetchMe(token);
      set({ user, hydrated: true });
    } catch {
      window.localStorage.removeItem(api.TOKEN_STORAGE_KEY);
      set({ user: null, token: null, hydrated: true });
    }
  },

  login: async (email, password) => {
    set({ busy: true });
    try {
      const session = await api.login({ email, password });
      window.localStorage.setItem(api.TOKEN_STORAGE_KEY, session.token);
      set({ token: session.token, user: session.user });
    } finally {
      set({ busy: false });
    }
  },

  register: async (username, email, password) => {
    set({ busy: true });
    try {
      const session = await api.register({ username, email, password });
      window.localStorage.setItem(api.TOKEN_STORAGE_KEY, session.token);
      set({ token: session.token, user: session.user });
    } finally {
      set({ busy: false });
    }
  },

  setup: async (username, email, password) => {
    set({ busy: true });
    try {
      const session = await api.setup({ username, email, password });
      window.localStorage.setItem(api.TOKEN_STORAGE_KEY, session.token);
      set({ token: session.token, user: session.user, hydrated: true });
    } finally {
      set({ busy: false });
    }
  },

  acceptToken: async (token) => {
    set({ busy: true });
    try {
      const user = await api.fetchMe(token);
      window.localStorage.setItem(api.TOKEN_STORAGE_KEY, token);
      set({ token, user, hydrated: true });
      return user;
    } finally {
      set({ busy: false });
    }
  },

  logout: () => {
    window.localStorage.removeItem(api.TOKEN_STORAGE_KEY);
    set({ token: null, user: null });
  },
}));
