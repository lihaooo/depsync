import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

/** Tailwind-aware className merge. */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function formatBytes(b?: number): string {
  if (!b || b < 0) return "0 B";
  if (b < 1024) return `${b} B`;
  if (b < 1048576) return `${(b / 1024).toFixed(1)} KB`;
  if (b < 1073741824) return `${(b / 1048576).toFixed(1)} MB`;
  return `${(b / 1073741824).toFixed(1)} GB`;
}

/** Convert #rrggbb → "r g b" channels for `rgb(var(--eco) / <alpha>)`. */
export function hexToChannels(hex: string): string {
  const m = hex.replace("#", "");
  const r = parseInt(m.slice(0, 2), 16);
  const g = parseInt(m.slice(2, 4), 16);
  const b = parseInt(m.slice(4, 6), 16);
  return `${r} ${g} ${b}`;
}

export const basename = (p: string): string => p.split(/[\\/]/).pop() || p;

/**
 * Join two path segments with the right separator for the platform implied by
 * the parent path (backslash on Windows-style paths, forward slash otherwise).
 * Avoids doubled separators when parent already ends in one. Used by the
 * folder picker when composing a "new folder" path under the current dir.
 */
export function joinPath(parent: string, child: string): string {
  if (!parent) return child;
  const sep = parent.includes("\\") ? "\\" : "/";
  const trimmed = parent.endsWith(sep) ? parent.slice(0, -1) : parent;
  return `${trimmed}${sep}${child}`;
}
