import { describe, test, expect, beforeAll, beforeEach } from "bun:test";

// zustand v5's persist defaults to `createJSONStorage(() => window.localStorage)`.
// bun:test has no `window`, so that access throws, createJSONStorage returns
// undefined, and every set warns "storage is currently unavailable". Install a
// window.localStorage stub BEFORE the store module is imported. Static imports
// are hoisted, so the store is imported dynamically inside beforeAll.
const mem = new Map<string, string>();
const localStorageStub = {
  getItem: (k: string) => (mem.has(k) ? mem.get(k)! : null),
  setItem: (k: string, v: string) => { mem.set(k, String(v)); },
  removeItem: (k: string) => { mem.delete(k); },
  clear: () => mem.clear(),
  key: (i: number) => Array.from(mem.keys())[i] ?? null,
  get length() { return mem.size; },
} as unknown as Storage;

let useUiStore: typeof import("./uiStore").useUiStore;
beforeAll(async () => {
  (globalThis as any).window = { localStorage: localStorageStub };
  ({ useUiStore } = await import("./uiStore"));
});

beforeEach(() => {
  useUiStore.setState({ mode: "download", recents: [], lastDir: "" });
});

describe("setMode", () => {
  test("switches download <-> upload", () => {
    useUiStore.getState().setMode("upload");
    expect(useUiStore.getState().mode).toBe("upload");
    useUiStore.getState().setMode("download");
    expect(useUiStore.getState().mode).toBe("download");
  });
});

describe("addRecent", () => {
  test("prepends new paths", () => {
    const { addRecent } = useUiStore.getState();
    addRecent("/a");
    addRecent("/b");
    expect(useUiStore.getState().recents).toEqual(["/b", "/a"]);
  });

  test("dedupes + moves existing path to front", () => {
    const { addRecent } = useUiStore.getState();
    addRecent("/a");
    addRecent("/b");
    addRecent("/a"); // already present -> promoted, not duplicated
    expect(useUiStore.getState().recents).toEqual(["/a", "/b"]);
  });

  test("caps the list at 6 entries (newest kept)", () => {
    const { addRecent } = useUiStore.getState();
    for (const p of ["/1", "/2", "/3", "/4", "/5", "/6", "/7", "/8"]) addRecent(p);
    const recents = useUiStore.getState().recents;
    expect(recents).toHaveLength(6);
    expect(recents[0]).toBe("/8");
    expect(recents[5]).toBe("/3");
  });
});

describe("setLastDir", () => {
  test("stores the last picker location", () => {
    useUiStore.getState().setLastDir("/some/dir");
    expect(useUiStore.getState().lastDir).toBe("/some/dir");
  });
});
