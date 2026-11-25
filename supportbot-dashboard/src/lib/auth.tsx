"use client";

import { createContext, useContext, useEffect, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { API_BASE_URL } from "@/lib/api";

interface AuthContextValue {
  token: string | null;
  user: { id: string; username: string; tenant_id: string } | null;
  login: () => Promise<void>;
  logout: () => void;
  ready: boolean;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [token, setToken] = useState<string | null>(null);
  const [user, setUser] = useState<AuthContextValue["user"]>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    let active = true;
    fetch(`${API_BASE_URL}/v1/auth/me`, {
      credentials: "include",
      headers: { Accept: "application/json" },
    }).then(async (response) => {
      if (!active) return;
      if (!response.ok) {
        setToken(null);
        setUser(null);
        setReady(true);
        return;
      }
      const payload = await response.json() as { user: NonNullable<AuthContextValue["user"]> };
      if (!active) return;
      setToken("__cookie__");
      setUser(payload.user);
      setReady(true);
    }).catch(() => {
      if (!active) return;
      setToken(null);
      setUser(null);
      setReady(true);
    });
    return () => { active = false; };
  }, []);

  const login = async () => {
    setToken("__cookie__");
    try {
      const response = await fetch(`${API_BASE_URL}/v1/auth/me`, {
        credentials: "include",
        headers: { Accept: "application/json" },
      });
      if (response.ok) {
        const payload = await response.json() as { user: NonNullable<AuthContextValue["user"]> };
        setUser(payload.user);
      } else {
        setToken(null);
        setUser(null);
      }
    } catch {
      setToken(null);
      setUser(null);
    }
  };
  const logout = async () => {
    try {
      await fetch(`${API_BASE_URL}/v1/auth/logout`, {
        method: "POST",
        credentials: "include",
      });
    } finally {
      setToken(null);
      setUser(null);
    }
  };
  return (
    <AuthContext.Provider value={{ token, user, login, logout, ready }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth must be used inside AuthProvider");
  return value;
}

export function Protected({ children }: { children: React.ReactNode }) {
  const { token, ready } = useAuth();
  const router = useRouter();
  const pathname = usePathname();
  useEffect(() => {
    if (ready && !token) router.replace(`/login?next=${encodeURIComponent(pathname)}`);
  }, [ready, token, pathname, router]);
  if (!ready) return null;
  if (!token) return null;
  return <>{children}</>;
}
