import { useEffect, useRef } from "react";
import { useJob } from "@/lib/useJob";
import { Progress } from "@/components/ui/progress";
import { cn } from "@/lib/utils";

export function ProgressConsole({ jobId }: { jobId: string | null }) {
  const job = useJob(jobId);
  const conRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (conRef.current) conRef.current.scrollTop = conRef.current.scrollHeight;
  }, [job.logs.length]);

  const pct = job.total > 0 ? (job.finished ? 100 : Math.min(100, Math.round((job.done / job.total) * 100))) : 0;
  if (!jobId) return null;

  const phase = job.finished ? (job.failed > 0 ? `完成（${job.failed} 个失败）` : "完成") : job.phase || "准备中…";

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
