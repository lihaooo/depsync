import { useEffect, useRef, useState } from "react";

export interface JobItem {
  name: string;
  status: "ok" | "skipped" | "fail";
  detail?: string;
}
export interface LogLine {
  id: number;
  message: string;
  level?: string;
  t: string;
}
export interface JobError {
  message: string;
  hint: string;
  retryable: boolean;
}
export interface JobState {
  phase: string;
  total: number;
  done: number;
  ok: number;
  skipped: number;
  failed: number;
  logs: LogLine[];
  items: JobItem[];
  finished: boolean;
  error?: JobError;
}

const INITIAL: JobState = {
  phase: "",
  total: 0,
  done: 0,
  ok: 0,
  skipped: 0,
  failed: 0,
  logs: [],
  items: [],
  finished: false,
};

/** Subscribe to a background job's SSE event stream and expose reactive state. */
export function useJob(jobId: string | null) {
  const [state, setState] = useState<JobState>(INITIAL);
  const logId = useRef(0);

  useEffect(() => {
    if (!jobId) return;
    setState({ ...INITIAL });
    logId.current = 0;

    const es = new EventSource(`/api/jobs/${jobId}/events`);
    const on = (type: string, fn: (d: any) => void) =>
      es.addEventListener(type, (e: MessageEvent) => fn(JSON.parse((e as MessageEvent).data || "{}")));

    on("phase", (d) => setState((s) => ({ ...s, phase: d.name })));
    on("total", (d) => setState((s) => ({ ...s, total: d.total || 0 })));
    on("progress", (d) => setState((s) => ({ ...s, done: d.done ?? s.done, total: d.total ?? s.total })));
    on("item", (d) => {
      const mark = d.status === "ok" ? "✓" : d.status === "skipped" ? "·" : "✗";
      const level = d.status === "fail" ? "error" : d.status === "skipped" ? "warn" : undefined;
      setState((s) => ({
        ...s,
        items: [...s.items, d],
        ok: s.ok + (d.status === "ok" ? 1 : 0),
        skipped: s.skipped + (d.status === "skipped" ? 1 : 0),
        failed: s.failed + (d.status === "fail" ? 1 : 0),
        logs: [
          ...s.logs,
          { id: logId.current++, message: `${mark} ${d.name}${d.detail ? " — " + d.detail : ""}`, level, t: new Date().toLocaleTimeString("zh-CN", { hour12: false }) },
        ],
      }));
    });
    on("log", (d) =>
      setState((s) => ({ ...s, logs: [...s.logs, { id: logId.current++, message: d.message, level: d.level, t: new Date().toLocaleTimeString("zh-CN", { hour12: false }) }] })),
    );
    on("summary", (d) =>
      setState((s) => ({
        ...s,
        ok: d.ok ?? s.ok,
        skipped: d.skipped ?? s.skipped,
        failed: d.failed ?? s.failed,
        total: d.total ?? s.total,
        done: d.total ?? s.total,
      })),
    );
    on("error", (d) => {
      // Structured error from the backend: {message, hint, retryable}. Tolerate
      // the legacy shape (a bare {message}) so older job streams still render.
      const message = typeof d === "string" ? d : d.message || "未知错误";
      const hint = (typeof d === "object" && d.hint) ? d.hint : "";
      const retryable = typeof d === "object" && d.retryable === true;
      const err: JobError = { message, hint, retryable };
      setState((s) => ({
        ...s,
        error: err,
        logs: [...s.logs, { id: logId.current++, message, level: "error", t: new Date().toLocaleTimeString("zh-CN", { hour12: false }) }],
      }));
    });
    es.addEventListener("done", (e: MessageEvent) => {
      // The terminal frame carries the authoritative summary so final counts
      // are correct even if intermediate progress/summary frames were missed.
      const d = JSON.parse(e.data || "{}");
      setState((s) => {
        const next: JobState = { ...s, finished: true };
        const sum = d.summary;
        if (sum) {
          next.ok = sum.ok ?? s.ok;
          next.skipped = sum.skipped ?? s.skipped;
          next.failed = sum.failed ?? s.failed;
          next.total = sum.total ?? s.total;
          next.done = sum.total ?? s.done;
        }
        return next;
      });
      es.close();
    });
    es.onerror = () => es.close();

    return () => es.close();
  }, [jobId]);

  return state;
}
