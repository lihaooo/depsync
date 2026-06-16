import { describe, test, expect } from "bun:test";
import { ECOSYSTEMS, LIVE_ECOSYSTEMS, ecoById, isEcoReady, missingTools } from "./ecosystems";
import type { ToolStatus } from "@/types";

const tool = (id: string, found: boolean): ToolStatus => ({
  id,
  name: id,
  found,
  path: found ? "/x" : null,
  purpose: "",
  downloadUrl: "",
});

describe("LIVE_ECOSYSTEMS", () => {
  test("all are live", () => {
    expect(LIVE_ECOSYSTEMS.every((e) => e.status === "live")).toBe(true);
  });
  test("exactly npm/maven/pypi/go", () => {
    expect(LIVE_ECOSYSTEMS.map((e) => e.id).sort()).toEqual(["go", "maven", "npm", "pypi"]);
  });
  test("planned (soon) ones are hidden from LIVE but kept in registry", () => {
    expect(ECOSYSTEMS.length).toBeGreaterThan(LIVE_ECOSYSTEMS.length);
    expect(ECOSYSTEMS.some((e) => e.status === "soon")).toBe(true);
  });
});

describe("ecoById", () => {
  test("finds by id", () => {
    expect(ecoById("npm")?.name).toBe("npm");
  });
  test("unknown -> undefined", () => {
    expect(ecoById("nope")).toBeUndefined();
  });
});

describe("isEcoReady / missingTools", () => {
  test("npm: all-required (npm must be present)", () => {
    const npm = ecoById("npm")!;
    expect(isEcoReady(npm, [tool("npm", true)])).toBe(true);
    expect(isEcoReady(npm, [tool("npm", false)])).toBe(false);
    expect(missingTools(npm, [tool("npm", false)])).toEqual(["npm"]);
    expect(missingTools(npm, [tool("npm", true)])).toEqual([]);
  });

  test("pypi: requireAny (uv OR pip)", () => {
    const pypi = ecoById("pypi")!;
    expect(isEcoReady(pypi, [tool("uv", true)])).toBe(true);
    expect(isEcoReady(pypi, [tool("pip", true)])).toBe(true);
    expect(isEcoReady(pypi, [tool("uv", false), tool("pip", false)])).toBe(false);
    // any one present -> nothing missing
    expect(missingTools(pypi, [tool("uv", true), tool("pip", false)])).toEqual([]);
    // none present -> both listed
    expect(missingTools(pypi, [tool("uv", false), tool("pip", false)])).toEqual(["uv", "pip"]);
  });
});
