"use client";

import Link from "next/link";
import { FormEvent, Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useAuth } from "@/lib/auth";
import { AuthShell } from "@/components/auth-shell";
import { Loading } from "@/components/ui";

function SignupForm() {
  const [tenantName, setTenantName] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const { login } = useAuth();
  const router = useRouter();
  const search = useSearchParams();

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (tenantName.trim().length < 2) {
      setError("Enter a workspace name.");
      return;
    }
    if (username.trim().length < 3) {
      setError("Username must contain at least 3 characters.");
      return;
    }
    if (password.length < 12) {
      setError("Password must contain at least 12 characters.");
      return;
    }
    if (password !== confirmPassword) {
      setError("Passwords do not match.");
      return;
    }
    setSubmitting(true);
    setError("");
    try {
      const response = await fetch(`${process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080"}/v1/auth/signup`, {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          tenant_name: tenantName.trim(),
          username: username.trim(),
          password,
        }),
      });
      if (!response.ok) {
        const payload = await response.json().catch(() => null) as { error?: { code?: string } } | null;
        if (payload?.error?.code === "forbidden") {
          setError("Public signup is not enabled.");
        } else if (payload?.error?.code === "rate_limited") {
          setError("Too many signup attempts. Please wait and try again.");
        } else {
          setError("The account could not be created.");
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
      <h2>Create your workspace</h2>
      <p>Set up the workspace and its first administrator.</p>
      <label htmlFor="tenant-name">
        Workspace name
        <input id="tenant-name" value={tenantName} onChange={(event) => setTenantName(event.target.value)} maxLength={120} autoComplete="organization" />
      </label>
      <label htmlFor="username">
        Username
        <input id="username" value={username} onChange={(event) => setUsername(event.target.value)} maxLength={128} autoComplete="username" />
      </label>
      <label htmlFor="password">
        Password
        <span className="password-row">
          <input id="password" type={showPassword ? "text" : "password"} value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="new-password" />
          <button type="button" className="reveal" aria-pressed={showPassword} onClick={() => setShowPassword((visible) => !visible)}>
            {showPassword ? "Hide" : "Show"}
          </button>
        </span>
        <small>At least 12 characters.</small>
      </label>
      <label htmlFor="confirm-password">
        Confirm password
        <input id="confirm-password" type={showPassword ? "text" : "password"} value={confirmPassword} onChange={(event) => setConfirmPassword(event.target.value)} autoComplete="new-password" />
      </label>
      {error ? <div className="notice error" role="alert" style={{ margin: 0 }}>{error}</div> : null}
      <button className="button primary block" type="submit" disabled={submitting}>{submitting ? "Creating…" : "Create workspace"}</button>
      <Link className="auth-link" href="/login">Already have an account? <span>Sign in</span></Link>
    </form>
  );
}

export default function SignupPage() {
  return (
    <AuthShell>
      <Suspense fallback={<Loading />}>
        <SignupForm />
      </Suspense>
    </AuthShell>
  );
}
