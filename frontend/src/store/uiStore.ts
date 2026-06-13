import { create } from "zustand";
import { persist } from "zustand/middleware";

/** Client-persisted UI state: recently selected paths + last picker location. */
interface UiState {
  recents: string[];
  lastDir: string;
  addRecent: (p: string) => void;
  setLastDir: (p: string) => void;
}

export const useUiStore = create<UiState>()(
  persist(
    (set) => ({
      recents: [],
      lastDir: "",
      addRecent: (p) =>
        set((s) => ({ recents: [p, ...s.recents.filter((x) => x !== p)].slice(0, 6) })),
      setLastDir: (p) => set({ lastDir: p }),
    }),
    { name: "depsync-ui" },
  ),
);
