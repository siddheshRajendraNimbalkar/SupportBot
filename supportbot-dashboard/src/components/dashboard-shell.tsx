"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Protected, useAuth } from "@/lib/auth";
import { Close, Logo } from "@/components/icons";

const links = [
  { href: "/dashboard", label: "Overview", match: (p: string) => p === "/dashboard" },
  { href: "/dashboard/bots", label: "Bots", match: (p: string) => p.startsWith("/dashboard/bots") },
  { href: "/demo", label: "Playground", match: (p: string) => p.startsWith("/demo") },
];

export function DashboardShell({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  const pathname = usePathname();
  const router = useRouter();
  const { logout, user } = useAuth();
  const navRef = useRef<HTMLElement>(null);

  // Slide the indicator under the active link without extra React state.
  useEffect(() => {
    const nav = navRef.current;
    if (!nav) return;
    const place = () => {
      const active = nav.querySelector<HTMLElement>('a[aria-current="page"]');
      if (!active) {
        nav.dataset.ready = "false";
        return;
      }
      nav.style.setProperty("--x", `${active.offsetLeft}px`);
      nav.style.setProperty("--w", `${active.offsetWidth}px`);
      nav.dataset.ready = "true";
    };
    place();
    const observer = new ResizeObserver(place);
    observer.observe(nav);
    return () => observer.disconnect();
  }, [pathname, user]);

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => event.key === "Escape" && setOpen(false);
    document.addEventListener("keydown", onKey);
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = "";
    };
  }, [open]);

  const signOut = () => {
    logout();
    router.replace("/login");
  };

  return (
    <Protected>
      <header className="shell-header">
        <Link href="/dashboard" className="wordmark" aria-label="SupportBot overview">
          <Logo /> supportbot
        </Link>
        <nav className="nav-pill" ref={navRef} aria-label="Main navigation">
          <span className="nav-indicator" aria-hidden="true" />
          {links.map((link) => (
            <Link key={link.href} href={link.href} aria-current={link.match(pathname) ? "page" : undefined}>
              {link.label}
            </Link>
          ))}
        </nav>
        <div className="shell-user">
          {user ? (
            <>
              <span className="avatar" aria-hidden="true">{user.username.charAt(0)}</span>
              <span className="who">{user.username}</span>
            </>
          ) : null}
          <button className="button small" onClick={signOut}>Sign out</button>
        </div>
        <button className="button small menu-button" aria-expanded={open} aria-controls="menu-overlay" onClick={() => setOpen(true)}>
          Menu
        </button>
      </header>

      <div id="menu-overlay" className={`menu-overlay ${open ? "open" : ""}`} aria-hidden={!open}>
        <div className="menu-top">
          <span className="wordmark"><Logo /> supportbot</span>
          <button className="button small" onClick={() => setOpen(false)} aria-label="Close navigation" tabIndex={open ? 0 : -1}>
            <Close size={16} /> Close
          </button>
        </div>
        <nav className="menu-links" aria-label="Mobile navigation">
          {links.map((link) => (
            <Link
              key={link.href}
              href={link.href}
              aria-current={link.match(pathname) ? "page" : undefined}
              tabIndex={open ? 0 : -1}
              onClick={() => setOpen(false)}
            >
              {link.label}
            </Link>
          ))}
        </nav>
        <div className="menu-foot">
          <span>{user?.username}</span>
          <button className="button small" onClick={signOut} tabIndex={open ? 0 : -1}>Sign out</button>
        </div>
      </div>

      <main className="page">{children}</main>
    </Protected>
  );
}
