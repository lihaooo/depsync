import { useState } from "react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { useAppStore } from "@/store/appStore";
import { Wrench, RefreshCw, ExternalLink, Loader2 } from "lucide-react";

export function ToolsPage() {
  const tools = useAppStore((s) => s.tools);
  const refreshTools = useAppStore((s) => s.refreshTools);
  const [busy, setBusy] = useState(false);
  const refresh = async () => {
    setBusy(true);
    await refreshTools();
    setBusy(false);
  };

  return (
    <Card>
      <CardHeader>
        <div className="grid size-8 place-items-center rounded-md border border-eco/30 bg-eco/10 text-eco">
          <Wrench className="size-4" />
        </div>
        <CardTitle>本机工具</CardTitle>
        <CardDescription>检测构建与包管理器是否已安装</CardDescription>
        <Button size="sm" variant="secondary" className="ml-auto" onClick={refresh} disabled={busy}>
          {busy ? <Loader2 className="animate-spin" /> : <RefreshCw />} 重新检测
        </Button>
      </CardHeader>
      <CardContent>
        <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(230px,1fr))]">
          {!tools.length && <div className="col-span-full py-8 text-center text-sm text-muted-foreground">检测中…</div>}
          {tools.map((t) => (
            <div
              key={t.id}
              className="rounded-lg border border-border border-l-[3px] bg-black/20 p-3.5"
              style={{ borderLeftColor: t.found ? "hsl(var(--success))" : "hsl(var(--destructive))" }}
            >
              <div className="mb-1.5 flex items-center gap-2.5">
                <div
                  className="grid size-8 shrink-0 place-items-center rounded-md border"
                  style={{
                    borderColor: t.found ? "hsl(var(--success) / 0.35)" : "hsl(var(--destructive) / 0.35)",
                    color: t.found ? "hsl(var(--success))" : "hsl(var(--destructive))",
                    background: t.found ? "hsl(var(--success) / 0.1)" : "hsl(var(--destructive) / 0.1)",
                  }}
                >
                  <Wrench className="size-4" />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[13.5px] font-semibold">{t.name}</div>
                  <div className="truncate text-[11px] text-muted-foreground">{t.purpose}</div>
                </div>
                <Badge variant={t.found ? "ok" : "error"}>{t.found ? "INSTALLED" : "MISSING"}</Badge>
              </div>
              {t.version && <div className="font-mono text-[11px] text-muted-foreground">{t.version}</div>}
              {t.found && t.path && <div className="mt-1 break-all font-mono text-[10px] text-muted-foreground/70">{t.path}</div>}
              {!t.found && (
                <a
                  href={t.downloadUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="mt-2.5 inline-flex items-center gap-1.5 rounded-md bg-eco-grad px-3 py-1.5 text-xs font-semibold text-primary-foreground shadow-glow-sm transition-all hover:brightness-110"
                >
                  <ExternalLink /> 下载 {t.name}
                </a>
              )}
            </div>
          ))}
        </div>
      </CardContent>
    </Card>
  );
}
