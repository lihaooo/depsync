import { useLocation } from "react-router-dom";
import { useAppStore, useConnected } from "@/store/appStore";
import { LIVE_ECOSYSTEMS, ecoById, isEcoReady } from "@/config/ecosystems";
import { ModeSwitch } from "./ModeSwitch";
import { cn } from "@/lib/utils";

export function Topbar() {
  const loc = useLocation();
  const connected = useConnected();
  const tools = useAppStore((s) => s.tools);

  let crumb = "总览";
  let title = "概览";
  if (loc.pathname.startsWith("/eco/")) {
    const e = ecoById(loc.pathname.split("/")[2]);
    crumb = "生态系统";
    title = e ? `${e.name} · ${e.fullName}` : "生态系统";
  } else if (loc.pathname === "/tools") {
    crumb = "系统";
    title = "工具检测";
  } else if (loc.pathname === "/ak") {
    crumb = "系统";
    title = "AK 连接";
  }

  const live = LIVE_ECOSYSTEMS;
  const liveReady = live.filter((e) => isEcoReady(e, tools)).length;

  return (
    <header className="sticky top-0 z-20 flex items-center gap-3 border-b border-border bg-background/60 px-6 py-3 backdrop-blur-md">
      <div className="shrink-0">
        <div className="font-mono text-[10px] uppercase tracking-wider text-muted-foreground/70">{crumb}</div>
        <h1 className="text-[19px] font-bold tracking-tight">{title}</h1>
      </div>
      <div className="flex flex-1 justify-center">
        <ModeSwitch />
      </div>
      <div className="ml-auto flex flex-wrap items-center gap-2">
        <Chip tone={connected ? "ok" : "err"} dot>{connected ? "AK LINKED" : "AK OFFLINE"}</Chip>
        <Chip tone={liveReady === live.length ? "ok" : "warn"} dot>{`TOOLS ${liveReady}/${live.length}`}</Chip>
      </div>
    </header>
  );
}

function Chip({ children, tone = "default", dot = true }: { children: React.ReactNode; tone?: "default" | "ok" | "warn" | "err"; dot?: boolean }) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-2 rounded-full border px-3 py-1 font-mono text-xs font-semibold",
        tone === "ok" && "border-success/30 bg-success/10 text-success",
        tone === "warn" && "border-warning/30 bg-warning/10 text-warning",
        tone === "err" && "border-destructive/30 bg-destructive/10 text-destructive",
        tone === "default" && "border-border bg-white/[0.03] text-muted-foreground",
      )}
    >
      {dot && (
        <span
          className={cn(
            "size-2 rounded-full",
            tone === "ok" && "animate-pulse-dot bg-success shadow-[0_0_8px_hsl(var(--success))]",
            tone === "warn" && "bg-warning shadow-[0_0_8px_hsl(var(--warning))]",
            tone === "err" && "bg-destructive",
            tone === "default" && "bg-primary shadow-[0_0_8px_hsl(var(--primary))]",
          )}
        />
      )}
      {children}
    </span>
  );
}
