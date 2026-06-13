import { create } from "zustand";
import { api } from "@/lib/api";
import type { DepSyncConfig, ToolStatus, RepoInfo, QuickPaths } from "@/types";

const EMPTY_QP: QuickPaths = { home: "", desktop: "", downloads: "", project: "" };

interface AppState {
  config: DepSyncConfig | null;
  akPath: string;
  port: number;
  quickPaths: QuickPaths;
  tools: ToolStatus[];
  repos: string[];
  loaded: boolean;
  connecting: boolean;

  loadState: () => Promise<void>;
  refreshTools: () => Promise<void>;
  testAk: (akUrl: string, token: string) => Promise<{ ok: boolean; repos?: RepoInfo[]; error?: string }>;
  saveConfig: (patch: Partial<DepSyncConfig>) => Promise<void>;
}

export const useAppStore = create<AppState>((set, get) => ({
  config: null,
  akPath: "",
  port: 0,
  quickPaths: EMPTY_QP,
  tools: [],
  repos: [],
  loaded: false,
  connecting: false,

  loadState: async () => {
    const st = await api<{ config: DepSyncConfig; akPath: string; port: number; quickPaths: QuickPaths }>("/api/state");
    if (st) {
      set({
        config: st.config ?? null,
        akPath: st.akPath ?? "",
        port: st.port ?? 0,
        quickPaths: st.quickPaths ?? get().quickPaths,
        repos: st.config?.repos ?? [],
        loaded: true,
      });
    }
  },

  refreshTools: async () => {
    const r = await api<{ tools: ToolStatus[] }>("/api/tools");
    if (r?.tools) set({ tools: r.tools });
  },

  testAk: async (akUrl, token) => {
    set({ connecting: true });
    try {
      const r = await api<{ ok: boolean; repos: RepoInfo[]; error?: string }>("/api/ak/test", {
        method: "POST",
        body: { akUrl, token },
      });
      if (r?.ok) {
        const repos = r.repos ?? [];
        const keys = repos.map((x) => x.key);
        set((s) => ({ config: { ...(s.config as DepSyncConfig), akUrl, token, repos: keys }, repos: keys }));
        await get().saveConfig({ akUrl, token, repos: keys });
        return { ok: true, repos };
      }
      return { ok: false, error: r?.error ?? "未知错误" };
    } finally {
      set({ connecting: false });
    }
  },

  saveConfig: async (patch) => {
    const r = await api<{ config: DepSyncConfig }>("/api/config", { method: "POST", body: patch });
    if (r?.config) set({ config: r.config });
  },
}));

/** Whether an AK connection is configured. */
export const useConnected = () => useAppStore((s) => !!(s.config?.akUrl && s.config?.token));

/** Tool lookup helper. */
export const useTool = (id: string) => useAppStore((s) => s.tools.find((t) => t.id === id));
