import { useState, type ReactNode } from "react";
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAppStore } from "@/store/appStore";
import { Link2, Loader2, Info } from "lucide-react";
import type { RepoInfo } from "@/types";

export function AkPage() {
  const config = useAppStore((s) => s.config);
  const testAk = useAppStore((s) => s.testAk);
  const [akUrl, setAkUrl] = useState(config?.akUrl || "");
  const [token, setToken] = useState(config?.token || "");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<ReactNode>(null);

  const run = async () => {
    setBusy(true);
    setResult(null);
    const r = await testAk(akUrl.trim(), token.trim());
    setBusy(false);
    if (r.ok && r.repos) {
      const repos = r.repos;
      setResult(
        <div>
          <div className="rounded-md border border-success/30 bg-success/10 px-3 py-2 text-xs text-success">
            连接成功，发现 {repos.length} 个仓库。
          </div>
          <div className="mt-2.5 max-h-[300px] overflow-auto rounded-md border border-border">
            <table className="w-full text-xs">
              <thead className="sticky top-0 bg-card">
                <tr>
                  <Th>仓库</Th>
                  <Th>格式</Th>
                  <Th>类型</Th>
                </tr>
              </thead>
              <tbody>
                {repos.length ? (
                  repos.map((x: RepoInfo) => (
                    <tr key={x.key} className="border-t border-border">
                      <td className="px-3 py-1.5 font-mono">{x.key}</td>
                      <td className="px-3 py-1.5 font-mono text-muted-foreground">{x.pkg_format || "—"}</td>
                      <td className="px-3 py-1.5 font-mono text-muted-foreground">{x.repo_type || "—"}</td>
                    </tr>
                  ))
                ) : (
                  <tr>
                    <td colSpan={3} className="px-3 py-6 text-center text-muted-foreground">
                      无仓库
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>,
      );
    } else {
      setResult(
        <div className="rounded-md border border-warning/30 bg-warning/10 px-3 py-2 text-xs text-[#f3d08a]">连接失败：{r.error}</div>,
      );
    }
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <div className="grid size-8 place-items-center rounded-md border border-eco/30 bg-eco/10 text-eco">
            <Link2 className="size-4" />
          </div>
          <CardTitle>Artifact Keeper 连接</CardTitle>
          <CardDescription>配置服务器地址与访问令牌，测试并拉取仓库列表</CardDescription>
        </CardHeader>
        <CardContent className="max-w-xl space-y-3.5">
          <div className="space-y-1.5">
            <Label>服务器地址 (URL)</Label>
            <Input className="font-mono" placeholder="https://artifact-keeper.intra" value={akUrl} onChange={(e) => setAkUrl(e.target.value)} />
          </div>
          <div className="space-y-1.5">
            <Label>访问令牌 (token)</Label>
            <Input className="font-mono" type="password" placeholder="ak token" value={token} onChange={(e) => setToken(e.target.value)} />
          </div>
          <Button variant="eco" onClick={run} disabled={busy}>
            {busy ? <Loader2 className="animate-spin" /> : <Link2 />} 测试连接
          </Button>
          {result}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <div className="grid size-8 place-items-center rounded-md border border-eco/30 bg-eco/10 text-eco">
            <Info className="size-4" />
          </div>
          <CardTitle>说明</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="rounded-md border border-primary/20 bg-primary/[0.07] px-3 py-2 text-xs text-muted-foreground">
            令牌可通过 <Kbd>ak auth token create</Kbd> 生成。连接信息保存在本地 <Kbd>depsync.config.json</Kbd>，仅用于调用 Artifact Keeper REST API / npm publish。
          </div>
        </CardContent>
      </Card>
    </div>
  );
}

function Th({ children }: { children: ReactNode }) {
  return <th className="px-3 py-2 text-left font-mono text-[10px] uppercase tracking-wider text-muted-foreground">{children}</th>;
}
function Kbd({ children }: { children: ReactNode }) {
  return (
    <span className="mx-0.5 rounded border border-border bg-white/5 px-1.5 py-0.5 font-mono text-[11px] text-foreground">{children}</span>
  );
}
