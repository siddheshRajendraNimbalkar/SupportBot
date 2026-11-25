"use client";

import Link from "next/link";
import { Arrow } from "@/components/icons";

export function Loading({ label = "Loading" }: { label?: string }) {
  return (
    <div className="loading" role="status">
      <span className="loader" aria-hidden="true"><i /><i /><i /></span>
      {label}…
    </div>
  );
}

export function EmptyState({
  title,
  children,
  action,
}: {
  title: string;
  children?: React.ReactNode;
  action?: { href: string; label: string };
}) {
  return (
    <div className="empty-state">
      <h3>{title}</h3>
      {children ? <p>{children}</p> : null}
      {action ? (
        <Link className="button primary" href={action.href}>{action.label}</Link>
      ) : null}
    </div>
  );
}

export function Notice({ type = "info", message }: { type?: "info" | "success" | "error"; message: string }) {
  return <div className={`notice ${type}`} role={type === "error" ? "alert" : "status"}>{message}</div>;
}

export function StatusPill({ status }: { status: string }) {
  return <span className={`status ${status}`}>{status}</span>;
}

export function RoundArrow() {
  return <span className="round-arrow"><Arrow /></span>;
}

export function PageHead({
  title,
  crumbs,
  aside,
}: {
  title: React.ReactNode;
  crumbs?: { href?: string; label: string }[];
  aside?: React.ReactNode;
}) {
  return (
    <header className="page-head">
      <div>
        {crumbs?.length ? (
          <nav className="crumbs" aria-label="Breadcrumb">
            {crumbs.map((crumb) =>
              crumb.href ? (
                <Link key={crumb.label} href={crumb.href}>{crumb.label}</Link>
              ) : (
                <span key={crumb.label} aria-current="page">{crumb.label}</span>
              ),
            )}
          </nav>
        ) : null}
        <h1>{title}</h1>
      </div>
      {aside ? <div className="head-aside">{aside}</div> : null}
    </header>
  );
}
