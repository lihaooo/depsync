import { create } from "zustand";
import { persist } from "zustand/middleware";

export type WorkMode = "download" | "upload";

/** Client-persisted UI state: work mode + recently selected paths + last picker location. */
interface UiState {
  /** Which side of the workflow to focus on (download = internet, upload = intranet). */
  mode: WorkMode;
  recents: string[];
  lastDir: string;
  setMode: (m: WorkMode) => void;
  addRecent: (p: string) => void;
  setLastDir: (p: string) => void;
}

export const useUiStore = create<UiState>()(
  persist(
    (set) => ({
      mode: "download",
      recents: [],
      lastDir: "",
      setMode: (mode) => set({ mode }),
      addRecent: (p) =>
        set((s) => ({ recents: [p, ...s.recents.filter((x) => x !== p)].slice(0, 6) })),
      setLastDir: (p) => set({ lastDir: p }),
    }),
    { name: "depsync-ui" },
  ),
);
