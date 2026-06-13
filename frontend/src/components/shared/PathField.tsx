import { useState, type ReactNode } from "react";
import { FolderOpen, ScanSearch } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { usePicker } from "./DirectoryPicker";
import { api } from "@/lib/api";
import { toast } from "sonner";

interface Props {
  label: string;
  value: string;
  onChange: (v: string) => void;
  file?: boolean;
  hint?: string;
  scan?: { endpoint: string; key: string; file: string };
}

export function PathField({ label, value, onChange, file, hint, scan }: Props) {
  const pick = usePicker();
  const [scanOut, setScanOut] = useState<ReactNode>(null);

  async function runScan() {
    if (!value || !scan) return;
    setScanOut(<div className="text-muted-foreground">扫描中…</div>);
    const r = await api<{ packages?: { name: string; version: string }[]; count?: number; pom?: string; error?: string }>(
      scan.endpoint,
      { method: "POST", body: { [scan.key]: value } },
    );
    if (r?.error) {
      setScanOut(<div className="text-destructive">{r.error}</div>);
      return;
    }
    if (r.packages) {
      setScanOut(
        <div>
          <div className="text-success">{scan.file} · {r.count ?? r.packages.length} 项</div>
        </div>,
      );
      toast.success(`${scan.file} · ${r.count ?? r.packages.length} 项`);
    } else {
      setScanOut(<div className="text-success">已找到 {scan.file}{r.pom ? ` · ${r.pom}` : ""}</div>);
      toast.success(`已找到 ${scan.file}`);
    }
  }

  return (
    <div className="space-y-1.5">
      <div className="flex gap-2">
        <Input
          className="font-mono"
          value={value}
          placeholder={file ? "选择或粘贴文件路径…" : "选择或粘贴目录路径…"}
          onChange={(e) => onChange(e.target.value)}
        />
        <Button
          type="button"
          size="sm"
          variant="secondary"
          className="shrink-0"
          onClick={async () => {
            const p = await pick({ title: label, start: value, selectDir: !file, acceptFile: file });
            if (p) onChange(p);
          }}
        >
          <FolderOpen /> 浏览
        </Button>
        {scan && (
          <Button type="button" size="sm" variant="outline" className="shrink-0" onClick={runScan} disabled={!value}>
            <ScanSearch /> 扫描
          </Button>
        )}
      </div>
      {hint && <div className="font-mono text-[11px] text-muted-foreground">{hint}</div>}
      {scanOut && <div className="rounded-md border border-border bg-black/20 px-3 py-2 text-xs">{scanOut}</div>}
    </div>
  );
}
