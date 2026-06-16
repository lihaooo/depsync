import { useParams } from "react-router-dom";
import type { CSSProperties } from "react";
import { Globe, Download, Folder, Upload, ChevronRight, AlertTriangle } from "lucide-react";
import { ecoById, isEcoReady, missingTools } from "@/config/ecosystems";
import { useAppStore, useConnected } from "@/store/appStore";
import { useUiStore } from "@/store/uiStore";
import { hexToChannels } from "@/lib/utils";
import { Card, CardHeader, CardTitle, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { FlowCard } from "./FlowCard";
import type { LucideIcon } from "lucide-react";

export function EcosystemPage() {
  const { id } = useParams();
  const eco = ecoById(id || "");
  const tools = useAppStore((s) => s.tools);
  const mode = useUiStore((s) => s.mode);
  const connected = useConnected();

  if (!eco) return <div className="text-muted-foreground">未找到该生态系统。</div>;

  const ready = isEcoReady(eco, tools);
  const missing = missingTools(eco, tools);
  // In download mode, readiness = build tools present; in upload mode = AK linked.
  const badgeVariant =
    eco.status !== "live" ? "default" : mode === "download" ? (ready ? "ok" : "warn") : connected ? "ok" : "warn";
  const badgeText =
    eco.status !== "live"
      ? "ROADMAP"
      : mode === "download"
        ? ready
          ? "READY"
          : "TOOLS MISSING"
        : connected
          ? "AK LINKED"
          : "AK NEEDED";

  return (
    <div className="space-y-4" style={{ "--eco": hexToChannels(eco.accent) } as CSSProperties}>
      <Card className="flex items-center gap-3 rounded-lg px-4 py-3">
        <div className="grid size-11 place-items-center rounded-lg border border-eco/40 bg-eco/10 text-eco shadow-glow-sm">
          <eco.icon className="size-5" />
        </div>
        <div className="flex-1">
          <div className="text-[15px] font-bold">{eco.fullName}</div>
          <div className="font-mono text-[11px] text-muted-foreground">
            format: {eco.format} · tools: {eco.tools.join(", ") || "—"}
          </div>
        </div>
        <Badge variant={badgeVariant}>{badgeText}</Badge>
      </Card>

      {eco.status !== "live" ? (
        <Card>
          <CardHeader>
            <div className="grid size-8 place-items-center rounded-md border border-eco/30 bg-eco/10 text-eco">
              <eco.icon className="size-4" />
            </div>
            <CardTitle>{eco.name} · 路线图</CardTitle>
            <Badge variant="default" className="ml-auto">
              SOON
            </Badge>
          </CardHeader>
          <CardContent className="space-y-3">
            <div className="rounded-md border border-primary/20 bg-primary/[0.07] px-3 py-2 text-xs text-muted-foreground">
              计划实现：<span className="font-mono text-foreground">{eco.plan}</span>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <RoadNode icon={Globe} label="互联网源" />
              <ChevronRight className="size-4 text-eco" />
              <RoadNode icon={Download} label="本机工具下载" />
              <ChevronRight className="size-4 text-eco" />
              <RoadNode icon={Folder} label="暂存目录" />
              <ChevronRight className="size-4 text-eco" />
              <RoadNode icon={Upload} label="REST API 推送" />
            </div>
            <div className="font-mono text-[11px] text-muted-foreground">
              需要工具：{eco.tools.join(" · ") || "—"} · 仓库格式：{eco.format}
            </div>
          </CardContent>
        </Card>
      ) : mode === "download" ? (
        <>
          {missing.length > 0 && (
            <div className="flex items-start gap-2 rounded-md border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-[#f3d08a]">
              <AlertTriangle className="mt-0.5 size-3.5 shrink-0" />
              <span>
                缺少工具：<b>{missing.join(", ")}</b>。请到 <a href="#/tools" className="underline">工具检测</a> 安装后再继续。
              </span>
            </div>
          )}
          <FlowCard eco={eco} kind="download" />
        </>
      ) : (
        <FlowCard eco={eco} kind="upload" />
      )}
    </div>
  );
}

function RoadNode({ icon: Icon, label }: { icon: LucideIcon; label: string }) {
  return (
    <div className="inline-flex items-center gap-1.5 rounded-md border border-dashed border-border bg-black/20 px-3 py-2 font-mono text-xs text-muted-foreground">
      <Icon className="size-3.5 opacity-70" />
      {label}
    </div>
  );
}
