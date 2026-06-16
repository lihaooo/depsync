import { describe, test, expect } from "bun:test";
import { cn, formatBytes, hexToChannels, basename } from "./utils";

describe("cn", () => {
  test("merges class strings", () => {
    expect(cn("a", "b")).toBe("a b");
  });
  test("drops falsy + conditionals", () => {
    expect(cn("a", false && "b", undefined, null, "c")).toBe("a c");
  });
});

describe("formatBytes", () => {
  test("boundaries", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(1024)).toBe("1.0 KB");
    expect(formatBytes(1048576)).toBe("1.0 MB");
  });
});

describe("hexToChannels", () => {
  test("hex -> 'r g b' channels", () => {
    expect(hexToChannels("#22d3ee")).toBe("34 211 238"); // cyan
    expect(hexToChannels("#cb3837")).toBe("203 56 55"); // npm red
  });
});

describe("basename", () => {
  test("windows backslash + posix slash", () => {
    expect(basename("C:\\Users\\user\\file.txt")).toBe("file.txt");
    expect(basename("/home/user/dir")).toBe("dir");
  });
});

describe("formatBytes (boundaries)", () => {
  test("byte / KB / GB edges", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(1023)).toBe("1023 B");
    expect(formatBytes(2048)).toBe("2.0 KB");
    expect(formatBytes(1073741824)).toBe("1.0 GB");
  });
  test("undefined / negative -> 0 B", () => {
    expect(formatBytes(undefined)).toBe("0 B");
    expect(formatBytes(-1)).toBe("0 B");
  });
});

describe("cn (tailwind-aware merge)", () => {
  test("later conflicting utility wins (same property)", () => {
    expect(cn("p-2", "p-4")).toBe("p-4");
    expect(cn("px-2 px-4")).toBe("px-4");
  });
  test("non-conflicting utilities are all kept", () => {
    expect(cn("p-2", "text-red-500")).toBe("p-2 text-red-500");
  });
});

describe("hexToChannels (edge)", () => {
  test("black -> 0 0 0", () => {
    expect(hexToChannels("#000000")).toBe("0 0 0");
  });
  test("white -> 255 255 255", () => {
    expect(hexToChannels("#ffffff")).toBe("255 255 255");
  });
});
