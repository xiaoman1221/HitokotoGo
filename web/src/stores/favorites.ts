import { create } from "zustand";

import * as api from "../lib/api";
import type { FavoriteItem, Sentence } from "../types";

interface FavoritesState {
  items: FavoriteItem[];
  ids: string[];
  loading: boolean;
  loadedFor: number | null;
  load: (token: string, userId: number, force?: boolean) => Promise<void>;
  toggle: (sentence: Sentence, token: string) => Promise<"added" | "removed">;
  remove: (uuid: string, token: string) => Promise<void>;
  reset: () => void;
}

export const useFavoritesStore = create<FavoritesState>((set, get) => ({
  items: [],
  ids: [],
  loading: false,
  loadedFor: null,

  load: async (token, userId, force = false) => {
    if (!force && get().loadedFor === userId) return;
    set({ loading: true });
    try {
      const items = await api.fetchFavorites(token);
      set({ items, ids: items.map((item) => item.uuid), loadedFor: userId });
    } finally {
      set({ loading: false });
    }
  },

  toggle: async (sentence, token) => {
    if (get().ids.includes(sentence.uuid)) {
      await api.deleteFavorite(token, sentence.uuid);
      set((state) => ({ ids: state.ids.filter((id) => id !== sentence.uuid), items: state.items.filter((item) => item.uuid !== sentence.uuid) }));
      return "removed";
    }
    await api.createFavorite(token, sentence.uuid);
    const item: FavoriteItem = { uuid: sentence.uuid, created_at: new Date().toISOString(), sentence };
    set((state) => ({ ids: [sentence.uuid, ...state.ids], items: [item, ...state.items] }));
    return "added";
  },

  remove: async (uuid, token) => {
    await api.deleteFavorite(token, uuid);
    set((state) => ({ ids: state.ids.filter((id) => id !== uuid), items: state.items.filter((item) => item.uuid !== uuid) }));
  },

  reset: () => set({ items: [], ids: [], loadedFor: null, loading: false }),
}));
