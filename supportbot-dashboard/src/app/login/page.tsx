"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { FormEvent, Suspense, useState } from "react";
import { useAuth } from "@/lib/auth";
import { API_BASE_URL } from "@/lib/api";
import { AuthShell } from "@/components/auth-shell";
import { Loading } from "@/components/ui";

function LoginForm() {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const { login } = useAuth();
  const router = useRouter();
  const search = useSearchParams();

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (username.trim().length < 3) {
      setError("Enter a valid username.");
      return;
    }
    if (password.length < 12) {
      setError("Password must contain at least 12 characters.");
      return;
    }
    setSubmitting(true);
    setError("");
    try {
      const response = await fetch(`${API_BASE_URL}/v1/auth/login`, {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username: username.trim(), password }),
      });
      if (!response.ok) {
        const payload = await response.json().catch(() => null) as { error?: { code?: string } } | null;
        if (payload?.error?.code === "rate_limited") {
          setError("Too many login attempts. Please wait and try again.");
        } else {
          setError("Invalid username or password.");
        }
        return;
      }
      await login();
      router.replace(search.get("next") ?? "/dashboard");
      router.refresh();
    } catch {
      setError("Unable to connect. Please try again.");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form className="auth-form" onSubmit={submit}>
      <h2>Welcome back</h2>
      <p>Sign in with your administrator username and password.</p>
      <label htmlFor="username">
        Username
        <input id="username" value={username} onChange={(event) => setUsername(event.target.value)} autoComplete="username" />
      </label>
      <label htmlFor="password">
        Password
        <span className="password-row">
          <input id="password" type={showPassword ? "text" : "password"} value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="current-password" />
          <button type="button" className="reveal" aria-pressed={showPassword} onClick={() => setShowPassword((visible) => !visible)}>
            {showPassword ? "Hide" : "Show"}
          </button>
        </span>
      </label>
      {error ? <div className="notice error" role="alert" style={{ margin: 0 }}>{error}</div> : null}
      <button className="button primary block" type="submit" disabled={submitting}>{submitting ? "Signing in…" : "Sign in"}</button>
      <Link className="auth-link" href="/signup">New here? <span>Create a workspace</span></Link>
    </form>
  );
}

export default function LoginPage() {
  return (
    <AuthShell>
      <Suspense fallback={<Loading />}>
        <LoginForm />
      </Suspense>
    </AuthShell>
  );
}
