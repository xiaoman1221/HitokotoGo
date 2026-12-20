import { create } from "zustand";

import type { DisplayMode, RuntimeConfig, Sentence } from "../types";

interface QuoteState {
  config: RuntimeConfig | null;
  sentence: Sentence | null;
  mode: DisplayMode | null;
  sequence: number;
  loading: boolean;
  error: string | null;
  initialize: () => Promise<void>;
  loadQuote: () => Promise<void>;
}

let initialization: Promise<void> | null = null;

export const useQuoteStore = create<QuoteState>((set, get) => ({
  config: null,
  sentence: null,
  mode: null,
  sequence: 0,
  loading: false,
  error: null,

  initialize: () => {
    if (initialization) return initialization;
    initialization = (async () => {
      try {
        const query = window.location.search;
        const response = await fetch(`/api/v1/client-config${query}`, { cache: "no-store" });
        if (!response.ok) throw new Error(`请求失败: ${response.status}`);
        const config = (await response.json()) as RuntimeConfig;
        set({ config });
        if (config.initial_sentence?.uuid) {
          set((state) => ({ sentence: config.initial_sentence, mode: "initial", sequence: state.sequence + 1 }));
        } else if (config.no_refresh) {
          set({ mode: "missing", sentence: null });
        } else {
          await get().loadQuote();
        }
      } catch (reason) {
        set({ error: reason instanceof Error ? reason.message : "请求失败", loading: false });
      }
    })();
    return initialization;
  },

  loadQuote: async () => {
    if (get().loading) return;
    set({ loading: true });
    try {
      const response = await fetch("/v2?min_length=0&max_length=500", { method: "GET", cache: "no-store" });
      if (!response.ok) throw new Error(`请求失败: ${response.status}`);
      const sentence = (await response.json()) as Sentence;
      set((state) => ({ sentence, mode: "normal", sequence: state.sequence + 1, loading: false, error: null }));
    } catch (reason) {
      set({ loading: false, error: reason instanceof Error ? reason.message : "句子加载失败" });
    }
  },
}));
