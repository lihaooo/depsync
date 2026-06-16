import { useNavigate } from "react-router-dom";
import type { CSSProperties } from "react";
import { Globe, Download, Folder, Upload, Zap, Server, ChevronRight } from "lucide-react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { LIVE_ECOSYSTEMS, isEcoReady } from "@/config/ecosystems";
import { useAppStore, useConnected } from "@/store/appStore";
import { useUiStore } from "@/store/uiStore";
import { hexToChannels, cn } from "@/lib/utils";
import type { Ecosystem } from "@/types";

export function OverviewPage() {
  const nav = useNavigate();
  const tools = useAppStore((s) => s.tools);
  const connected = useConnected();
  const isDownload = useUiStore((s) => s.mode) === "download";
  const ready = tools.filter((t) => t.found).length;
  const live = LIVE_ECOSYSTEMS.length;

  const metrics: { v: string; cls: string; l: string; s: string }[] = [
    { v: `${ready}/${tools.length || "—"}`, cls: ready >= (tools.length || 1) ? "text-success" : "text-destructive", l: "工具就绪", s: "本机构建/包管理器" },
    { v: connected ? "LINKED" : "OFFLINE", cls: connected ? "text-success" : "text-destructive", l: "AK 连接", s: connected ? "已配置" : "未配置" },
    { v: `${live}`, cls: "text-success", l: "已支持生态", s: "npm · maven · pypi · go" },
    { v: isDownload ? "下载端" : "上传端", cls: "text-eco", l: "当前模式", s: isDownload ? "互联网机器" : "内网机器" },
  ];

  return (
    <div className="space-y-4">
      <div className="grid gap-3 [grid-template-columns:repeat(auto-fit,minmax(150px,1fr))]">
        {metrics.map((m, i) => (
          <div key={i} className="glass hud relative overflow-hidden rounded-lg p-4">
            <div className={cn("font-display text-[26px] font-bold leading-none", m.cls)}>{m.v}</div>
            <div className="mt-2 text-[10px] uppercase tracking-wider text-muted-foreground">{m.l}</div>
            <div className="mt-0.5 break-all font-mono text-[11px] text-muted-foreground/80">{m.s}</div>
            <div className="pointer-events-none absolute -right-5 -top-5 size-[70px] rounded-full bg-[radial-gradient(circle,rgb(var(--eco)/0.22),transparent_70%)]" />
          </div>
        ))}
      </div>

      <Card>
        <CardHeader>
          <div className="grid size-8 place-items-center rounded-md border border-eco/30 bg-eco/10 text-eco">
            <Zap className="size-4" />
          </div>
          <CardTitle>同步流水线</CardTitle>
          <CardDescription>{isDownload ? "互联网端：调用本机工具把依赖下载到暂存目录" : "内网端：通过 REST API 把暂存目录推送进制品库"}</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="flex flex-wrap items-stretch gap-2">
            <PipeNode icon={Globe} title="互联网源" sub="npm / Maven / PyPI / Go / NuGet …" />
            <PipeArrow />
            <PipeNode icon={Download} title="下载" sub="调用本机工具拉取到暂存目录" highlight={isDownload} />
            <PipeArrow />
            <PipeNode icon={Folder} title="暂存" sub=".tgz / .m2 / wheels …" />
            <PipeArrow />
            <PipeNode icon={Upload} title="REST API" sub="推送至内网 Artifact Keeper" highlight={!isDownload} />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="grid size-8 place-items-center rounded-md border border-eco/30 bg-eco/10 text-eco">
            <Server className="size-4" />
          </div>
          <CardTitle>制品库总览</CardTitle>
          <CardDescription>点击进入对应生态系统的下载 / 上传流程</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(200px,1fr))]">
            {LIVE_ECOSYSTEMS.map((e) => (
              <EcoTile key={e.id} eco={e} onClick={() => nav(`/eco/${e.id}`)} />
            ))}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="grid size-8 place-items-center rounded-md border border-eco/30 bg-eco/10 text-eco">
            <Zap className="size-4" />
          </div>
          <CardTitle>快速开始</CardTitle>
          <CardDescription>{isDownload ? "互联网端 · 三步下载依赖到暂存目录" : "内网端 · 三步上传到制品库"}</CardDescription>
        </CardHeader>
        <CardContent>
          {isDownload ? (
            <ol className="m-0 list-decimal space-y-1 pl-5 text-muted-foreground">
              <li>
                进入 <a href="#/tools" className="text-eco underline">工具检测</a>，确认 npm / mvn / uv·pip / go 已就绪（缺失可一键下载）。
              </li>
              <li>
                选择生态系统（如 <a href="#/eco/npm" className="text-eco underline">npm</a>），拖入清单文件、选定输出目录后<b className="text-foreground">下载</b>依赖。
              </li>
              <li>
                把暂存目录迁移到内网机器，然后切到右上角「<b className="text-foreground">上传端</b>」继续。
              </li>
            </ol>
          ) : (
            <ol className="m-0 list-decimal space-y-1 pl-5 text-muted-foreground">
              <li>
                进入 <a href="#/ak" className="text-eco underline">AK 连接</a>，填写服务器地址与令牌并测试连接。
              </li>
              <li>
                选择生态系统（如 <a href="#/eco/npm" className="text-eco underline">npm</a>），选定迁移过来的暂存目录与目标仓库后<b className="text-foreground">上传</b>。
              </li>
              <li>
                内网即可 <span className="font-mono text-foreground">install / pull / restore</span> 使用这些依赖。
              </li>
            </ol>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function PipeNode({ icon: Icon, title, sub, highlight }: { icon: typeof Globe; title: string; sub: string; highlight?: boolean }) {
  return (
    <div
      className={cn(
        "relative flex-1 rounded-md border border-border bg-black/30 p-3.5 [min-width:130px]",
        highlight && "border-eco/40 shadow-[inset_0_0_18px_-12px_rgb(var(--eco))]",
      )}
    >
      <div className="mb-1 flex items-center gap-1.5 font-mono text-xs font-semibold tracking-tight">
        <Icon className="size-3.5 text-eco" />
        {title}
      </div>
      <p className="m-0 text-[11px] text-muted-foreground">{sub}</p>
    </div>
  );
}
function PipeArrow() {
  return <div className="grid place-items-center text-eco [min-width:22px]"><ChevronRight className="size-4" /></div>;
}

function EcoTile({ eco, onClick }: { eco: Ecosystem; onClick: () => void }) {
  const tools = useAppStore((s) => s.tools);
  const ready = eco.status === "live" && isEcoReady(eco, tools);
  return (
    <button
      onClick={onClick}
      style={{ ["--eco" as string]: hexToChannels(eco.accent), ["--tw" as string]: eco.accent } as CSSProperties}
      className="group relative overflow-hidden rounded-lg border border-border bg-white/[0.02] p-3.5 text-left transition-all hover:-translate-y-0.5 hover:border-eco/55 hover:shadow-glow"
    >
      <span className="absolute inset-y-0 left-0 w-[3px] bg-eco shadow-[0_0_12px_rgb(var(--eco))]" />
      <div className="mb-2.5 flex items-center gap-2.5">
        <div className="grid size-[30px] place-items-center rounded-md border border-eco/35 bg-eco/15 text-eco">
          <eco.icon className="size-4" />
        </div>
        <div className="min-w-0 flex-1">
          <div className="truncate text-[14px] font-semibold">{eco.name}</div>
          <div className="truncate font-mono text-[11px] text-muted-foreground">{eco.fullName}</div>
        </div>
        <Badge variant={eco.status === "live" ? (ready ? "ok" : "warn") : "default"}>
          {eco.status === "live" ? (ready ? "READY" : "SETUP") : "SOON"}
        </Badge>
      </div>
      <div className="flex flex-wrap gap-1.5">
        <span className="rounded border border-border bg-black/30 px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">format:{eco.format}</span>
        {eco.tools.map((t) => {
          const f = tools.find((x) => x.id === t);
          const bad = eco.status === "live" && f && !f.found;
          return (
            <span
              key={t}
              className={cn(
                "rounded border px-1.5 py-0.5 font-mono text-[10px]",
                bad ? "border-destructive/30 bg-destructive/10 text-destructive" : "border-border bg-black/30 text-muted-foreground",
              )}
            >
              {t}
              {f ? (f.found ? "✓" : "✗") : ""}
            </span>
          );
        })}
      </div>
    </button>
  );
}
