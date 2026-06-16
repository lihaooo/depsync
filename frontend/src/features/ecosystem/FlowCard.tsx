import { useEffect, useState } from "react";
import { Download, Upload, Loader2, AlertTriangle } from "lucide-react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { DropZone } from "@/components/shared/DropZone";
import { PathField } from "@/components/shared/PathField";
import { RepoField } from "@/components/shared/RepoField";
import { Combobox } from "@/components/shared/Combobox";
import { ProgressConsole } from "@/components/shared/ProgressConsole";
import { useConnected, useAppStore } from "@/store/appStore";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import type { Ecosystem, FieldDef, FlowDef } from "@/types";

function defaults(fields: FieldDef[]): Record<string, any> {
  const v: Record<string, any> = {};
  for (const f of fields) {
    if (f.type === "seg" && f.options) v[f.key!] = f.options[0][0];
    else if (f.default !== undefined) v[f.key!] = f.default;
  }
  return v;
}

export function FlowCard({ eco, kind }: { eco: Ecosystem; kind: "download" | "upload" }) {
  const flow = eco[kind] as FlowDef;
  const [vals, setVals] = useState<Record<string, any>>(() => defaults(flow.fields));
  const [jobId, setJobId] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const connected = useConnected();
  const config = useAppStore((s) => s.config);
  const baseDir = useAppStore((s) => s.quickPaths.downloads || s.quickPaths.desktop || s.quickPaths.home);
  const isDl = kind === "download";
  const set = (k: string, v: any) => setVals((s) => ({ ...s, [k]: v }));

  // Auto-fill a default staging dir (<base>/depsync/<eco>) for DOWNLOAD output
  // fields only — only if the user hasn't typed one. Upload source directories
  // must NEVER get a default: they live on a different machine (the intranet
  // host) and pointing at the wrong path silently uploads nothing or the wrong
  // tree. The user has to choose an upload dir explicitly.
  useEffect(() => {
    if (!isDl || !baseDir) return;
    const sep = baseDir.includes("\\") ? "\\" : "/";
    const fallback = [baseDir, "depsync", eco.id].join(sep);
    setVals((prev) => {
      let changed = false;
      const next = { ...prev };
      for (const f of flow.fields) {
        if (f.autoOutput && f.key && !next[f.key]) {
          next[f.key] = fallback;
          changed = true;
        }
      }
      return changed ? next : prev;
    });
  }, [baseDir, eco.id, flow.fields, isDl]);

  async function run() {
    setErr(null);
    const dz = flow.fields.find((f) => f.type === "dropzone");
    if (dz && !vals[dz.storeKey!]) {
      setErr("请先拖入文件。");
      return;
    }
    const missing = flow.fields.find((f) => (f.type === "dir" || f.type === "file") && !vals[f.key!]);
    if (missing) {
      setErr(`请选择「${missing.label}」。`);
      return;
    }
    if (!isDl && (!vals.repo || !config?.akUrl)) {
      setErr("请填写目标仓库并先连接 AK。");
      return;
    }

    const body: Record<string, any> = { ...vals };
    if (!isDl) {
      body.akUrl = config!.akUrl;
      body.token = config!.token;
    }

    setRunning(true);
    setJobId(null);
    const r = await api<{ jobId?: string; error?: string }>(flow.endpoint, { method: "POST", body });
    setRunning(false);
    if (!r || r.error || !r.jobId) {
      setErr(r?.error || "无法启动任务");
      return;
    }
    setJobId(r.jobId);
  }

  const Icon = isDl ? Download : Upload;

  return (
    <Card>
      <CardHeader>
        <div className="grid size-8 place-items-center rounded-md border border-eco/30 bg-eco/10 text-eco">
          <Icon className="size-4" />
        </div>
        <div>
          <CardTitle>{flow.title}</CardTitle>
          <CardDescription>{flow.desc}</CardDescription>
        </div>
        {flow.badge && <span className="step-badge ml-auto">{flow.badge}</span>}
      </CardHeader>
      <CardContent className="space-y-3.5">
        {!isDl && !connected && (
          <div className="flex items-start gap-2 rounded-md border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-[#f3d08a]">
            <AlertTriangle className="mt-0.5 size-3.5 shrink-0" />
            <span>
              尚未连接 Artifact Keeper。请先到 <a href="#/ak" className="underline">AK 连接</a> 配置并测试。
            </span>
          </div>
        )}
        {flow.fields.map((f) => (
          <FieldRow key={f.key || f.storeKey} f={f} eco={eco} vals={vals} set={set} />
        ))}
        {err && <div className="rounded-md border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-[#f3d08a]">{err}</div>}
        <Button variant="eco" onClick={run} disabled={running}>
          {running ? <Loader2 className="animate-spin" /> : <Icon />}
          {isDl ? "开始下载" : "开始上传"}
        </Button>
        <ProgressConsole jobId={jobId} onRetry={run} />
      </CardContent>
    </Card>
  );
}

function FieldRow({ f, eco, vals, set }: { f: FieldDef; eco: Ecosystem; vals: Record<string, any>; set: (k: string, v: any) => void }) {
  const key = f.key || f.storeKey || "";

  if (f.type === "dropzone") {
    return (
      <DropZone
        label={f.label}
        sub={f.sub}
        parse={f.parse!}
        storeKey={f.storeKey!}
        value={vals[f.storeKey!]}
        onChange={(v) => set(f.storeKey!, v)}
      />
    );
  }

  return (
    <div className="space-y-1.5">
      <Label>{f.label}</Label>
      {f.type === "dir" && (
        <PathField label={f.label} value={vals[key] || ""} onChange={(v) => set(key, v)} hint={f.hint} scan={f.scan ? eco.scan : undefined} />
      )}
      {f.type === "file" && <PathField label={f.label} value={vals[key] || ""} onChange={(v) => set(key, v)} hint={f.hint} file />}
      {f.type === "text" && (
        <Input
          className={f.mono ? "font-mono" : undefined}
          placeholder={f.placeholder}
          value={vals[key] ?? ""}
          onChange={(e) => set(key, e.target.value)}
        />
      )}
      {f.type === "combobox" && (
        <Combobox value={vals[key] ?? ""} onChange={(v) => set(key, v)} options={f.presets ?? []} placeholder={f.placeholder} />
      )}
      {f.type === "number" && (
        <Input
          type="number"
          min={1}
          max={32}
          className="max-w-[140px]"
          value={vals[key] ?? 4}
          onChange={(e) => set(key, Math.max(1, parseInt(e.target.value, 10) || 4))}
        />
      )}
      {f.type === "repo" && <RepoField value={vals[key] || ""} onChange={(v) => set(key, v)} />}
      {f.type === "seg" && f.options && (
        <div className="inline-flex gap-1 rounded-md border border-border bg-black/30 p-1">
          {f.options.map(([v, lbl]) => (
            <button
              key={v}
              type="button"
              onClick={() => set(key, v)}
              className={cn(
                "rounded px-3 py-1.5 text-xs font-semibold transition-all",
                vals[key] === v ? "bg-eco-grad text-primary-foreground shadow-glow-sm" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {lbl}
            </button>
          ))}
        </div>
      )}
      {f.type === "seg" && f.hint && <div className="font-mono text-[11px] text-muted-foreground">{f.hint}</div>}
    </div>
  );
}
