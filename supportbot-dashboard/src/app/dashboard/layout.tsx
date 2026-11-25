import { DashboardShell } from "@/components/dashboard-shell";
import { Suspense } from "react";

export const instant = false;

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  return (
    <Suspense fallback={<div className="loading">Loading dashboard…</div>}>
      <DashboardShell>{children}</DashboardShell>
    </Suspense>
  );
}
