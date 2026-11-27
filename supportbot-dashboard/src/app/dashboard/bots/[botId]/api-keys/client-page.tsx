"use client";

import { use, useCallback, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useBotName } from "@/lib/use-bot-name";
import { ApiKeyItem } from "@/lib/types";
import { EmptyState, Loading, Notice, PageHead, StatusPill } from "@/components/ui";

export default function APIKeysClientPage({ params }: { params: Promise<{ botId: string }> }) {
  const { botId } = use(params);
  const { token } = useAuth();
  const botName = useBotName(botId, token);
  const [keys, setKeys] = useState<ApiKeyItem[]>([]);
  const [name, setName] = useState("");
  const [origins, setOrigins] = useState("");
  const [secret, setSecret] = useState("");
  const [copied, setCopied] = useState(false);
  const [botIdCopied, setBotIdCopied] = useState(false);
  const [currentOrigin, setCurrentOrigin] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [version, setVersion] = useState(0);
  const reload = useCallback(() => setVersion((v) => v + 1), []);
  useEffect(() => {
    const origin = window.location.origin;
    setCurrentOrigin(origin);
  }, []);
  useEffect(() => {
    if (!token) return;
    let active = true;
    apiRequest<{ api_keys: ApiKeyItem[] }>(`/v1/admin/bots/${botId}/api-keys`, token)
      .then((payload) => { if (active) setKeys(payload.api_keys ?? []); })
      .catch((err) => { if (active) setError(err instanceof Error ? err.message : "Unable to load API keys"); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [token, botId, version]);
  const create = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!token) return;
    setError("");
    const configuredOrigins = origins
      .split(/\n|,/)
      .map((o) => {
        const trimmed = o.trim();
        try {
          const url = new URL(trimmed);
          return `${url.protocol}//${url.host}`;
        } catch {
          return trimmed;
        }
      })
      .filter(Boolean);
    if (configuredOrigins.length === 0) {
      setError("Enter the exact website origin where the widget will run, for example http://localhost:3001.");
      return;
    }
    const allowedOrigins = configuredOrigins;
    try {
      const created = await apiRequest<{ key: string }>(
        `/v1/admin/bots/${botId}/api-keys`,
        token,
        { method: "POST", body: JSON.stringify({ name, allowed_origins: allowedOrigins }) },
      );
      setSecret(created.key);
      setCopied(false);
      setBotIdCopied(false);
      setName("");
      setOrigins("");
      reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to create API key");
    }
  };
  return (
    <div>
      <PageHead
        title="API keys"
        crumbs={[{ href: "/dashboard/bots", label: "Bots" }, { href: `/dashboard/bots/${botId}`, label: botName || "Bot" }, { label: "API keys" }]}
      />
      {error ? <Notice type="error" message={error} /> : null}
      {secret ? (
        <section className="secret-panel" aria-live="polite">
          <h2>Copy your new key now</h2>
          <code>{secret}</code>
          <div className="secret-bot-id"><span>Bot ID</span><code>{botId}</code></div>
          <div className="action-row">
            <button className="button" type="button" onClick={async () => { await navigator.clipboard.writeText(secret); setCopied(true); }}>
              {copied ? "Copied" : "Copy key"}
            </button>
            <button className="button" type="button" onClick={async () => { await navigator.clipboard.writeText(botId); setBotIdCopied(true); }}>
              {botIdCopied ? "Copied bot ID" : "Copy bot ID"}
            </button>
          </div>
          <small>This key can’t be shown again after you leave this page. Keep the bot ID with it when configuring your widget.</small>
        </section>
      ) : null}
      <section className="split">
        <div className="split-copy">
          <h2>Create a key</h2>
          <p>Keys let your website talk to this bot. Limit each one to the sites that should use it.</p>
        </div>
        <form className="panel form" onSubmit={create}>
          <label>Bot ID<input value={botId} readOnly /></label>
          <label>Name (optional)<input value={name} maxLength={120} onChange={(event) => setName(event.target.value)} placeholder="Playground key" /></label>
          <label>Website origins for this key (one per line)<textarea rows={3} value={origins} onChange={(event) => setOrigins(event.target.value)} placeholder="http://localhost:3001" required /></label>
          <p className="field-hint">Enter the origin where your widget will run. The dashboard is at <code>{currentOrigin || "…"}</code>; if your app runs on another port, add that app’s origin instead.</p>
          <div className="action-row"><button className="button primary" type="submit">Create key</button></div>
        </form>
      </section>
      {loading ? <Loading /> : keys.length === 0 ? (
        <EmptyState title="No API keys">Create a key to authenticate public chat requests.</EmptyState>
      ) : (
        <div className="ledger">
          {keys.map((key) => (
            <div className="ledger-row" key={key.id}>
              <div>
                <div className="ledger-title">{key.name || "Unnamed key"}</div>
                <div className="ledger-sub">{key.allowed_origins?.length ? key.allowed_origins.join(", ") : "No browser origins allowed (server-side use only)"}</div>
              </div>
              <code className="key-prefix">{key.prefix}</code>
              <StatusPill status={key.status} />
              {key.status === "active" ? (
                <button className="button danger small" onClick={async () => { if (token && window.confirm("Revoke this API key?")) { await apiRequest(`/v1/admin/bots/${botId}/api-keys/${key.id}`, token, { method: "DELETE" }); reload(); } }}>Revoke</button>
              ) : <span className="ledger-slot" />}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
