import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Input } from "@/components/ui/input";
import { useAppStore } from "@/store/appStore";

export function RepoField({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  // Select the stable `repos` array directly — never return a fresh literal
  // (Zustand v5 uses useSyncExternalStore; a new ref each call => infinite
  // re-render / React error #185).
  const repos = useAppStore((s) => s.repos);

  if (!repos.length) {
    return (
      <Input
        className="font-mono"
        placeholder="输入 repo key（尚未获取仓库列表）"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  }

  return (
    <Select value={value || undefined} onValueChange={onChange}>
      <SelectTrigger>
        <SelectValue placeholder="选择目标仓库" />
      </SelectTrigger>
      <SelectContent>
        {repos.map((k) => (
          <SelectItem key={k} value={k}>
            {k}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
