import { NavLink } from "react-router-dom";
import { LayoutDashboard, Wrench, Link2 } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { ECOSYSTEMS } from "@/config/ecosystems";
import { useAppStore, useConnected } from "@/store/appStore";
import { cn, hexToChannels } from "@/lib/utils";

export function Sidebar() {
  const connected = useConnected();
  const port = useAppStore((s) => s.port);
  const akPath = useAppStore((s) => s.akPath);

  return (
    <aside className="flex min-h-0 flex-col border-r border-border bg-gradient-to-b from-[hsl(222_30%_8%/0.92)] to-[hsl(222_47%_5%/0.92)] backdrop-blur-md">
      <div className="flex items-center gap-3 px-4 pb-4 pt-5">
        <div className="grid size-10 place-items-center rounded-[11px] border border-primary/40 bg-black/40 shadow-[0_0_22px_-4px_hsl(var(--primary))]">
          <Logo />
        </div>
        <div>
          <div className="font-display text-[17px] font-extrabold tracking-wider">
            <span className="bg-cyan-violet bg-clip-text text-transparent">DepSync</span>
          </div>
          <div className="font-mono text-[10px] text-muted-foreground">offline sync terminal</div>
        </div>
      </div>

      <nav className="min-h-0 flex-1 overflow-y-auto px-3 pb-3">
        <div className="group-label">总览</div>
        <Item to="/" icon={LayoutDashboard} label="概览" end />

        <div className="group-label">生态系统</div>
        {ECOSYSTEMS.map((e) => (
          <NavLink
            key={e.id}
            to={`/eco/${e.id}`}
            style={{ ["--eco" as string]: hexToChannels(e.accent) }}
            className={({ isActive }) => cn("nav-item", isActive && "active")}
          >
            <span className="size-2 shrink-0 rounded-full" style={{ background: e.accent, boxShadow: `0 0 8px ${e.accent}` }} />
            <e.icon className="size-4 shrink-0 opacity-90" />
            <span>{e.name}</span>
            <span className={cn("tag", e.status === "live" ? "tag-live" : "tag-soon")}>{e.status === "live" ? "LIVE" : "SOON"}</span>
          </NavLink>
        ))}

        <div className="group-label">系统</div>
        <Item to="/ak" icon={Link2} label="AK 连接" />
        <Item to="/tools" icon={Wrench} label="工具检测" />
      </nav>

      <div className="border-t border-border px-4 py-3 font-mono text-[11px]">
        <div className="flex items-center gap-2 text-muted-foreground">
          <span
            className="size-2 rounded-full"
            style={{
              background: connected ? "hsl(var(--success))" : "hsl(var(--muted-foreground))",
              boxShadow: connected ? "0 0 8px hsl(var(--success))" : undefined,
              animation: connected ? "pulse-dot 2s ease-in-out infinite" : undefined,
            }}
          />
          {connected ? "AK LINKED" : "AK OFFLINE"}
        </div>
        <div className="mt-1.5 text-muted-foreground/70">PORT {port || "—"} · ak {akPath ? "ready" : "missing"}</div>
      </div>
    </aside>
  );
}

function Item({ to, icon: Icon, label, end }: { to: string; icon: LucideIcon; label: string; end?: boolean }) {
  return (
    <NavLink to={to} end={end} className={({ isActive }) => cn("nav-item", isActive && "active")}>
      <Icon className="size-4 shrink-0 opacity-90" />
      <span>{label}</span>
    </NavLink>
  );
}

function Logo() {
  return (
    <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="hsl(var(--primary))" strokeWidth={2.2} strokeLinecap="round">
      <path d="M8 9h8M8 13h8M8 17h5" />
    </svg>
  );
}
