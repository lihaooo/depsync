import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { Folder, File as FileIcon, ChevronRight, CornerLeftUp, House, MonitorDown, AppWindow, FolderCog, FolderPlus } from "lucide-react";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import { api } from "@/lib/api";
import { toast } from "sonner";
import { useAppStore } from "@/store/appStore";
import { useUiStore } from "@/store/uiStore";
import { cn, formatBytes, basename, joinPath } from "@/lib/utils";
import type { BrowseResult, FsEntry } from "@/types";

interface PickOpts {
  title?: string;
  selectDir?: boolean;
  start?: string;
  acceptFile?: boolean;
}
type PickFn = (opts?: PickOpts) => Promise<string | null>;

const PickerCtx = createContext<PickFn>(async () => null);
export const usePicker = () => useContext(PickerCtx);

export function PickerProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<{ opts: PickOpts; resolve: (p: string | null) => void } | null>(null);
  const pick: PickFn = (opts) => new Promise((resolve) => setState({ opts: opts ?? {}, resolve }));
  return (
    <PickerCtx.Provider value={pick}>
      {children}
      {state && <PickerDialog opts={state.opts} onDone={(p) => { state.resolve(p); setState(null); }} />}
    </PickerCtx.Provider>
  );
}

function PickerDialog({ opts, onDone }: { opts: PickOpts; onDone: (p: string | null) => void }) {
  const { title = "选择路径", selectDir = true, start, acceptFile = false } = opts;
  const quickPaths = useAppStore((s) => s.quickPaths);
  const recents = useUiStore((s) => s.recents);
  const addRecent = useUiStore((s) => s.addRecent);
  const lastDir = useUiStore((s) => s.lastDir);
  const setLastDir = useUiStore((s) => s.setLastDir);

  const [cwd, setCwd] = useState("");
  const [entries, setEntries] = useState<FsEntry[]>([]);
  const [parent, setParent] = useState<string | null>(null);
  const [addr, setAddr] = useState("");
  const [search, setSearch] = useState("");
  const [err, setErr] = useState<string | null>(null);
  // "new folder" inline-create state. When creating is true, an input row is
  // shown; submitting it calls /api/fs/mkdir under the current cwd.
  const [creating, setCreating] = useState(false);
  const [newName, setNewName] = useState("");

  async function load(p: string) {
    const r = await api<BrowseResult>("/api/fs/browse", { method: "POST", body: { path: p } });
    if (!r || r.error) { setErr(r?.error ?? "无法打开此路径"); setEntries([]); return; }
    setErr(null);
    setCwd(r.cwd);
    setEntries(r.entries ?? []);
    setParent(r.parent ?? null);
    setAddr(r.cwd);
    setSearch("");
    setLastDir(r.cwd);
  }

  useEffect(() => {
    load(start || lastDir || quickPaths.home || "");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function select(p: string) {
    addRecent(p);
    onDone(p);
  }

  // Create a new folder under the current cwd, then navigate into it. Mirrors
  // the native OS "New Folder" affordance so users can stage an output dir
  // without leaving the picker.
  async function createFolder() {
    const name = newName.trim();
    if (!name) return;
    // Block path separators in the name — creating nested dirs belongs in the
    // address bar, not the new-folder prompt.
    if (/[\\/]/.test(name)) {
      toast.error("文件夹名不能包含路径分隔符 \\ 或 /");
      return;
    }
    const target = joinPath(cwd, name);
    const r = await api<{ path?: string; error?: string }>("/api/fs/mkdir", {
      method: "POST",
      body: { path: target },
    });
    if (!r || r.error) {
      toast.error(r?.error || "创建文件夹失败");
      return;
    }
    setCreating(false);
    setNewName("");
    toast.success(`已创建 ${name}`);
    // Navigate into the freshly created folder so it's immediately selectable.
    load(target);
  }

  const quick = [
    { key: "home", label: "主目录", icon: House, path: quickPaths.home },
    { key: "desktop", label: "桌面", icon: MonitorDown, path: quickPaths.desktop },
    { key: "downloads", label: "下载", icon: AppWindow, path: quickPaths.downloads },
    { key: "project", label: "项目", icon: FolderCog, path: quickPaths.project },
  ].filter((q) => q.path);

  const shown = entries.filter((e) => !search || e.name.toLowerCase().includes(search.toLowerCase()));

  return (
    <Dialog open onOpenChange={(o) => !o && onDone(null)}>
      <DialogContent className="max-w-[640px] gap-0 p-0" hideClose>
        <DialogHeader>
          <Folder className="size-4 text-eco" />
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>

        <div className="flex gap-2 border-b border-border px-3 py-2">
          <Input
            className="font-mono"
            value={addr}
            placeholder="输入或粘贴路径，回车前往"
            onChange={(e) => setAddr(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); load(addr); } }}
          />
          <Button size="sm" onClick={() => load(addr)}>
            前往 <ChevronRight />
          </Button>
        </div>

        <div className="flex flex-wrap gap-1.5 border-b border-border px-3 py-2">
          {quick.map((q) => (
            <button key={q.key} onClick={() => load(q.path)} className="qa-chip">
              <q.icon className="size-3" />
              {q.label}
            </button>
          ))}
        </div>

        {recents.length > 0 && (
          <>
            <div className="px-3 pt-2 font-mono text-[9px] uppercase tracking-wider text-muted-foreground/70">最近选择</div>
            <div className="flex flex-wrap gap-1.5 px-3 pb-2 pt-1">
              {recents.map((p) => (
                <button key={p} title={p} onClick={() => select(p)} className="qa-chip rec">
                  <CornerLeftUp className="size-3" />
                  {basename(p)}
                </button>
              ))}
            </div>
          </>
        )}

        <div className="flex items-center gap-2 border-b border-border px-3 py-2">
          <Input placeholder="筛选当前目录…" value={search} onChange={(e) => setSearch(e.target.value)} />
          {selectDir && cwd && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="shrink-0"
              onClick={() => { setCreating((v) => !v); setNewName(""); }}
              title="在当前目录下新建文件夹"
            >
              <FolderPlus /> 新建
            </Button>
          )}
        </div>

        {creating && (
          <div className="flex items-center gap-2 border-b border-border bg-eco/[0.05] px-3 py-2">
            <FolderPlus className="size-4 shrink-0 text-eco" />
            <Input
              autoFocus
              placeholder="新文件夹名称…"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") { e.preventDefault(); createFolder(); }
                if (e.key === "Escape") { setCreating(false); setNewName(""); }
              }}
            />
            <Button type="button" size="sm" variant="eco" className="shrink-0" onClick={createFolder} disabled={!newName.trim()}>
              创建
            </Button>
          </div>
        )}

        <ScrollArea className="h-[300px]">
          <div className="p-2">
            {err && <div className="px-2 py-6 text-center text-sm text-destructive">{err}</div>}
            {!err && parent != null && (
              <Row icon={CornerLeftUp} label=".." onClick={() => load(parent === "" ? "" : parent)} />
            )}
            {!err &&
              shown.map((e) => (
                <Row
                  key={e.path}
                  icon={e.isDir ? Folder : FileIcon}
                  label={e.name}
                  aside={e.isDir ? undefined : formatBytes(e.size)}
                  onClick={() => (e.isDir ? load(e.path) : acceptFile ? select(e.path) : undefined)}
                />
              ))}
            {!err && !shown.length && <div className="px-2 py-6 text-center text-sm text-muted-foreground">{search ? "无匹配项" : "空目录"}</div>}
          </div>
        </ScrollArea>

        <div className="flex justify-end gap-2 border-t border-border px-4 py-3">
          <Button variant="ghost" size="sm" onClick={() => onDone(null)}>
            取消
          </Button>
          <Button variant="eco" size="sm" onClick={() => select(selectDir ? cwd : addr)}>
            {selectDir ? "选择此目录" : "选择文件"}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function Row({
  icon: Icon,
  label,
  aside,
  onClick,
}: {
  icon: React.ComponentType<{ className?: string }>;
  label: string;
  aside?: string;
  onClick?: () => void;
}) {
  return (
    <button
      onClick={onClick}
      className={cn(
        "flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-[13px] transition-colors",
        onClick ? "cursor-pointer hover:bg-eco/[0.07]" : "cursor-default opacity-90",
      )}
    >
      <Icon className="size-4 shrink-0 opacity-70" />
      <span className="flex-1 truncate">{label}</span>
      {aside && <span className="font-mono text-[11px] text-muted-foreground">{aside}</span>}
    </button>
  );
}
