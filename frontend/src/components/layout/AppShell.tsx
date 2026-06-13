import type { ReactNode } from "react";
import { Sidebar } from "./Sidebar";
import { Topbar } from "./Topbar";

export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="grid h-screen grid-cols-[252px_1fr] grid-rows-[minmax(0,1fr)] overflow-hidden">
      <Sidebar />
      <div className="flex min-h-0 min-w-0 flex-col">
        <Topbar />
        <main className="min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto w-full max-w-[1240px] px-6 pb-16 pt-5">{children}</div>
        </main>
      </div>
    </div>
  );
}
