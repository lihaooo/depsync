import { Download, Upload } from "lucide-react";
import { useUiStore } from "@/store/uiStore";
import { cn } from "@/lib/utils";

/** Global 下载端 / 上传端 focus toggle — persisted. Determines which flow each
 *  ecosystem page shows, so a user only sees the side they're working on. */
export function ModeSwitch() {
  const mode = useUiStore((s) => s.mode);
  const setMode = useUiStore((s) => s.setMode);

  return (
    <div className="inline-flex items-center gap-1 rounded-lg border border-border bg-black/30 p-1">
      <button
        type="button"
        onClick={() => setMode("download")}
        className={cn(
          "inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-semibold transition-all",
          mode === "download"
            ? "bg-cyan-violet text-primary-foreground shadow-[0_0_16px_-4px_hsl(var(--primary))]"
            : "text-muted-foreground hover:text-foreground",
        )}
      >
        <Download className="size-3.5" />
        下载端
      </button>
      <button
        type="button"
        onClick={() => setMode("upload")}
        className={cn(
          "inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-semibold transition-all",
          mode === "upload"
            ? "bg-cyan-violet text-primary-foreground shadow-[0_0_16px_-4px_hsl(var(--violet2))]"
            : "text-muted-foreground hover:text-foreground",
        )}
      >
        <Upload className="size-3.5" />
        上传端
      </button>
    </div>
  );
}
