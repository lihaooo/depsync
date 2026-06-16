import { useEffect, useRef, useState } from "react";
import { RotateCcw, ClipboardCopy, CheckCircle2, AlertOctagon } from "lucide-react";
import { useJob } from "@/lib/useJob";
import { Progress } from "@/components/ui/progress";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export function ProgressConsole({ jobId, onRetry }: { jobId: string | null; onRetry?: () => void }) {
  const job = useJob(jobId);
  const conRef = useRef<HTMLDivElement>(null);
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (conRef.current) conRef.current.scrollTop = conRef.current.scrollHeight;
  }, [job.logs.length]);

  const pct = job.total > 0 ? (job.finished ? 100 : Math.min(100, Math.round((job.done / job.total) * 100))) : 0;
  if (!jobId) return null;

  const phase = job.finished ? (job.failed > 0 ? `完成（${job.failed} 个失败）` : "完成") : job.phase || "准备中…";

  // A job is "failed" if the backend sent a structured error event OR any item
  // failed. The banner is the single, prominent verdict + actionable guidance.
  const hasError = job.finished && (!!job.error || job.failed > 0);

  async function copyReport() {
    const lines = [
      "DepSync 错误反馈",
      "================================",
      `时间: ${new Date().toISOString()}`,
      `任务阶段: ${job.phase}`,
      `统计: 成功 ${job.ok} / 跳过 ${job.skipped} / 失败 ${job.failed} / 总计 ${job.total}`,
      "",
      "错误信息:",
      job.error?.message || "(无结构化错误，见下方日志)",
      "",
      "排查建议:",
      job.error?.hint || "(无)",
      "",
      "日志 (最后 30 行):",
      ...job.logs.slice(-30).map((l) => `[${l.t}] ${l.level?.toUpperCase() || "INFO"} ${l.message}`),
    ];
    try {
      await navigator.clipboard.writeText(lines.join("\n"));
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // clipboard unavailable (intranet / non-secure context) — fall back to a
      // prompt so the user can still copy manually.
      window.prompt("复制以下错误信息后反馈：", lines.join("\n"));
    }
  }

  return (
    <div className="mt-4">
      <div className="mb-1.5 flex justify-between font-mono text-xs text-muted-foreground">
        <span>{phase}</span>
        <span>
          {job.total > 0 ? `${job.done}/${job.total} · ` : ""}
          {pct}%
        </span>
      </div>
      <Progress value={pct} />
      <div className="mt-3 grid grid-cols-3 gap-2.5">
        <Stat n={job.ok} label="成功" cls="text-success" />
        <Stat n={job.skipped} label="跳过/缓存" cls="text-primary" />
        <Stat n={job.failed} label="失败" cls="text-destructive" />
      </div>

      {hasError && (
        <div className="mt-3 rounded-md border border-destructive/40 bg-destructive/10 px-3.5 py-3">
          <div className="flex items-start gap-2">
            <AlertOctagon className="mt-0.5 size-4 shrink-0 text-destructive" />
            <div className="min-w-0 flex-1">
              <div className="text-sm font-semibold text-destructive">
                {job.error?.message || `${job.failed} 个操作失败`}
              </div>
              {job.error?.hint && (
                <div className="mt-1 whitespace-pre-wrap text-xs leading-relaxed text-destructive/80">
                  {job.error.hint}
                </div>
              )}
              <div className="mt-2.5 flex flex-wrap gap-2">
                {onRetry && (
                  <Button size="sm" variant="eco" onClick={onRetry}>
                    <RotateCcw className="size-3.5" />
                    重试
                  </Button>
                )}
                <Button size="sm" variant="outline" onClick={copyReport}>
                  {copied ? <CheckCircle2 className="size-3.5 text-success" /> : <ClipboardCopy className="size-3.5" />}
                  {copied ? "已复制" : "反馈 Bug（复制错误信息）"}
                </Button>
              </div>
            </div>
          </div>
        </div>
      )}

      <div
        ref={conRef}
        className="console-scan mt-3 h-[220px] overflow-auto rounded-md border border-border bg-black/60 p-3 font-mono text-xs leading-relaxed text-muted-foreground"
      >
        {job.logs.length === 0 && !job.finished && <div className="text-muted-foreground/50">▌ 等待任务启动…</div>}
        {job.logs.map((l) => (
          <div
            key={l.id}
            className={cn(
              "whitespace-pre-wrap break-words",
              l.level === "error" && "text-destructive",
              l.level === "warn" && "text-warning",
            )}
          >
            <span className="mr-2 text-muted-foreground/40">{l.t}</span>
            {l.message}
          </div>
        ))}
      </div>
    </div>
  );
}

function Stat({ n, label, cls }: { n: number; label: string; cls: string }) {
  return (
    <div className="rounded-md border border-border bg-black/20 px-3 py-2.5">
      <div className={cn("font-display text-xl font-bold tabular-nums", cls)}>{n}</div>
      <div className="mt-0.5 text-[10px] uppercase tracking-wider text-muted-foreground">{label}</div>
    </div>
  );
}
