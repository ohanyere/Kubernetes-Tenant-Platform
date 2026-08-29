import Link from "next/link";
import type { ReactNode } from "react";
import { isDemoMode } from "@/platform/platform-client";
const nav = [
  ["Overview", "/"],
  ["Tenants", "/tenants"],
  ["Create Tenant", "/tenants/new"],
  ["Profiles", "/profiles"],
  ["Activity", "/activity"],
  ["Platform Health", "/platform-health"],
];
export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="shell">
      <aside className="sidebar">
        <Link className="brand" href="/">
          Platform Console<small>Developer environments</small>
        </Link>
        <nav className="nav" aria-label="Primary navigation">
          {nav.map(([label, href]) => (
            <Link key={href} href={href}>
              {label}
            </Link>
          ))}
        </nav>
        <div className="sidebar-foot">Platform API · Tenant intent</div>
      </aside>
      <main className="main">
        <header className="topbar">
          <strong>Tenant Platform</strong>
          <span>{isDemoMode ? "Local demo · simulated platform state" : "Authenticated platform session"}</span>
        </header>
        <div className="content">{children}</div>
      </main>
    </div>
  );
}
