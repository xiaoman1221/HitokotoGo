import { create } from "zustand";

import type { Stats } from "../types";

interface StatsState {
  data: Stats | null;
  error: string | null;
  load: () => Promise<void>;
}

export const useStatsStore = create<StatsState>((set) => ({
  data: null,
  error: null,
  load: async () => {
    try {
      const response = await fetch("/stats/data", { method: "GET", cache: "no-store" });
      if (!response.ok) throw new Error(`请求失败: ${response.status}`);
      const data = (await response.json()) as Stats;
      set({ data, error: null });
    } catch (reason) {
      set({ error: reason instanceof Error ? reason.message : "加载统计数据失败" });
    }
  },
}));
