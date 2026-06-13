import { useRef, useState } from "react";
import { DownloadCloud, FileCheck2, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import type { PackageInfo } from "@/types";

interface Props {
  label: string;
  sub?: string;
  parse: "lockfile" | "pylock";
  storeKey: string;
  value: unknown;
  onChange: (value: unknown) => void;
}

interface Result {
  name: string;
  count: number;
  format?: string;
  packages?: PackageInfo[];
}

export function DropZone({ label, sub, parse, storeKey, value, onChange }: Props) {
  const [drag, setDrag] = useState(false);
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<Result | null>(null);
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  void storeKey;

  async function handle(file: File) {
    setBusy(true);
    setError(null);
    try {
      const content = await file.text();
      if (parse === "lockfile") {
        const r = await api<{ packages: PackageInfo[]; count: number; format?: string; error?: string }>("/api/npm/scan", {
          method: "POST",
          body: { content, filename: file.name },
        });
        if (r?.error) {
          setError(r.error);
          onChange(null);
          setResult(null);
          toast.error(r.error);
          return;
        }
        onChange(r.packages);
        setResult({ name: file.name, count: r.count, format: r.format, packages: r.packages });
        toast.success(`解析 ${file.name}（${r.format ?? "npm"}）：${r.count} 个依赖`);
      } else {
        // pylock: requirements.txt / uv.lock / pyproject.toml — detect + count.
        const r = await api<{ format?: string; count?: number; needsCompile?: boolean; error?: string }>("/api/pip/scan", {
          method: "POST",
          body: { content, filename: file.name },
        });
        onChange(content);
        if (r?.needsCompile) {
          setResult({ name: file.name, count: 0, format: r.format });
          toast.success(`${file.name}（${r.format}，下载时由 uv 解析）`);
        } else {
          setResult({ name: file.name, count: r?.count ?? 0, format: r.format });
          toast.success(`${file.name}（${r?.format ?? "requirements"}）：${r?.count ?? 0} 项`);
        }
      }
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      setError(msg);
      toast.error("读取失败：" + msg);
    } finally {
      setBusy(false);
    }
  }

  const hasContent = !!value || !!result;

  return (
    <div>
      <div
        role="button"
        tabIndex={0}
        onClick={() => inputRef.current?.click()}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            inputRef.current?.click();
          }
        }}
        onDragEnter={(e) => {
          e.preventDefault();
          setDrag(true);
        }}
        onDragOver={(e) => {
          e.preventDefault();
          setDrag(true);
        }}
        onDragLeave={(e) => {
          e.preventDefault();
          setDrag(false);
        }}
        onDrop={(e) => {
          e.preventDefault();
          e.stopPropagation();
          setDrag(false);
          const f = e.dataTransfer?.files?.[0];
          if (f) handle(f);
        }}
        className={cn(
          "relative flex cursor-pointer flex-col items-center gap-2 rounded-lg border-[1.5px] px-4 py-7 text-center outline-none transition-all focus-visible:ring-2 focus-visible:ring-eco/30",
          drag
            ? "border-eco border-solid bg-eco/10 shadow-glow-sm scale-[1.01]"
            : hasContent
              ? "border-success/50 border-solid"
              : "border-dashed border-border hover:border-eco/50 hover:bg-eco/[0.04]",
          busy && "pointer-events-none opacity-70",
        )}
      >
        {busy ? (
          <Loader2 className="size-7 animate-spin text-eco" />
        ) : result ? (
          <FileCheck2 className="size-7 text-success" />
        ) : (
          <DownloadCloud className="size-7 text-eco" />
        )}
        <div className="text-sm font-semibold">{busy ? "处理中…" : `拖入 ${label}`}</div>
        {sub && <div className="font-mono text-xs text-muted-foreground">{sub}</div>}
        <div className="text-[11px] text-muted-foreground">
          或 <span className="text-eco underline">点击选择文件</span>
        </div>
      </div>

      <input
        ref={inputRef}
        type="file"
        className="hidden"
        accept={parse === "lockfile" ? ".json,.yaml,.yml,.lock,application/json,text/yaml" : ".txt,.lock,.toml,text/plain"}
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f) handle(f);
        }}
      />

      {error && (
        <div className="mt-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          {error}
        </div>
      )}

      {result && !error && (
        <div className="mt-2">
          <div className="rounded-md border border-success/30 bg-success/10 px-3 py-2 text-xs text-success">
            {result.format && <span className="mr-1.5 rounded border border-success/30 bg-success/10 px-1.5 py-0.5 font-mono text-[10px] uppercase">{result.format}</span>}
            {result.name} · <b className="font-bold">{result.count}</b> 项
          </div>
          {result.packages && result.packages.length > 0 && (
            <div className="mt-2 max-h-[180px] overflow-auto rounded-md border border-border">
              <table className="w-full text-xs">
                <thead className="sticky top-0 bg-card">
                  <tr>
                    <th className="px-3 py-1.5 text-left font-mono text-[10px] uppercase tracking-wider text-muted-foreground">名称</th>
                    <th className="px-3 py-1.5 text-left font-mono text-[10px] uppercase tracking-wider text-muted-foreground">版本</th>
                  </tr>
                </thead>
                <tbody>
                  {result.packages.slice(0, 150).map((p, i) => (
                    <tr key={i} className="border-t border-border">
                      <td className="px-3 py-1 font-mono">{p.name}</td>
                      <td className="px-3 py-1 font-mono text-muted-foreground">{p.version}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {result.packages.length > 150 && <div className="px-3 py-1 text-[11px] text-muted-foreground">仅显示前 150 条</div>}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
