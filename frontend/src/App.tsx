import { useEffect } from "react";
import { HashRouter, Routes, Route, Navigate } from "react-router-dom";
import { TooltipProvider } from "@/components/ui/tooltip";
import { PickerProvider } from "@/components/shared/DirectoryPicker";
import { AppShell } from "@/components/layout/AppShell";
import { OverviewPage } from "@/features/overview/OverviewPage";
import { EcosystemPage } from "@/features/ecosystem/EcosystemPage";
import { ToolsPage } from "@/features/tools/ToolsPage";
import { AkPage } from "@/features/ak/AkPage";
import { useAppStore } from "@/store/appStore";

export default function App() {
  const loadState = useAppStore((s) => s.loadState);
  const refreshTools = useAppStore((s) => s.refreshTools);

  useEffect(() => {
    loadState();
    refreshTools();
  }, [loadState, refreshTools]);

  // Prevent the browser from navigating when a file is dropped outside a zone.
  useEffect(() => {
    const prevent = (e: DragEvent) => e.preventDefault();
    window.addEventListener("dragover", prevent);
    window.addEventListener("drop", prevent);
    return () => {
      window.removeEventListener("dragover", prevent);
      window.removeEventListener("drop", prevent);
    };
  }, []);

  return (
    <TooltipProvider delayDuration={200}>
      <PickerProvider>
        <HashRouter>
          <AppShell>
            <Routes>
              <Route path="/" element={<OverviewPage />} />
              <Route path="/eco/:id" element={<EcosystemPage />} />
              <Route path="/tools" element={<ToolsPage />} />
              <Route path="/ak" element={<AkPage />} />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Routes>
          </AppShell>
        </HashRouter>
      </PickerProvider>
    </TooltipProvider>
  );
}
