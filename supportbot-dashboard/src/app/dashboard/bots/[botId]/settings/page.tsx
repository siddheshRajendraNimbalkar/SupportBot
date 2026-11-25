"use client";

import { use, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useBotName } from "@/lib/use-bot-name";
import { BotConfig } from "@/lib/types";
import { Loading, Notice, PageHead } from "@/components/ui";

export default function SettingsPage({ params }: { params: Promise<{ botId: string }> }) {
  const { botId } = use(params);
  const { token } = useAuth();
  const botName = useBotName(botId, token);
  const [config, setConfig] = useState<BotConfig | null>(null);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState("");
  useEffect(() => {
    if (!token) return;
    apiRequest<BotConfig>(`/v1/admin/bots/${botId}/config`, token)
      .then(setConfig)
      .catch((err) => setError(err instanceof Error ? err.message : "Unable to load configuration"));
  }, [token, botId]);
  if (error && !config) return <Notice type="error" message={error} />;
  if (!config) return <Loading />;
  const update = (field: keyof BotConfig, value: string | number) =>
    setConfig((current) => current ? { ...current, [field]: value } : current);
  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!token || !config) return;
    if (!config.bot_name.trim()) { setSaved(""); setError("Bot name is required."); return; }
    if (config.similarity_threshold < 0 || config.similarity_threshold > 1) {
      setSaved("");
      setError("Similarity threshold must be between 0 and 1.");
      return;
    }
    setError("");
    setSaved("");
    try {
      const updated = await apiRequest<BotConfig>(`/v1/admin/bots/${botId}/config`, token, {
        method: "PUT",
        body: JSON.stringify(config),
      });
      setConfig(updated);
      setSaved("Configuration saved.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to save configuration");
    }
  };
  const initial = (config.bot_name || "B").charAt(0);
  return (
    <div>
      <PageHead
        title="Persona"
        crumbs={[{ href: "/dashboard/bots", label: "Bots" }, { href: `/dashboard/bots/${botId}`, label: botName || "Bot" }, { label: "Persona" }]}
      />
      {saved ? <Notice type="success" message={saved} /> : null}
      {error ? <Notice type="error" message={error} /> : null}
      <div className="settings-layout">
        <form className="settings-form" onSubmit={submit}>
          <section className="panel form">
            <h2>Identity</h2>
            <p>How the bot introduces itself.</p>
            <div className="cols-2">
              <label>Bot name<input value={config.bot_name} maxLength={120} onChange={(e) => update("bot_name", e.target.value)} /></label>
              <label>Company name<input value={config.company_name} onChange={(e) => update("company_name", e.target.value)} /></label>
            </div>
            <label>Language<input value={config.language} maxLength={35} onChange={(e) => update("language", e.target.value)} /></label>
          </section>

          <section className="panel form">
            <h2>Voice</h2>
            <p>What customers read first, and how the bot sounds.</p>
            <label>Greeting<input value={config.greeting} onChange={(e) => update("greeting", e.target.value)} /></label>
            <label>Tone<input value={config.tone} onChange={(e) => update("tone", e.target.value)} /></label>
            <label>Style notes<textarea rows={3} value={config.style_notes} onChange={(e) => update("style_notes", e.target.value)} /></label>
          </section>

          <section className="panel form">
            <h2>Boundaries</h2>
            <p>What the bot does when a question falls outside your documents.</p>
            <label>Response rules<textarea rows={4} value={config.response_rules} onChange={(e) => update("response_rules", e.target.value)} /></label>
            <label>Out-of-scope reply<textarea rows={3} value={config.out_of_scope_reply} onChange={(e) => update("out_of_scope_reply", e.target.value)} /></label>
            <label>Escalation contact<input value={config.escalation_contact} onChange={(e) => update("escalation_contact", e.target.value)} /></label>
          </section>

          <section className="panel form">
            <h2>Answer strictness</h2>
            <p>Higher values require retrieved answers to be more relevant before the bot responds.</p>
            <div className="threshold">
              <input
                type="range" min="0" max="1" step="0.01" aria-label="Similarity threshold"
                value={config.similarity_threshold}
                onChange={(e) => update("similarity_threshold", Number(e.target.value))}
              />
              <label>
                <span className="sr-only">Similarity threshold</span>
                <input
                  type="number" min="0" max="1" step="0.01" value={config.similarity_threshold}
                  onChange={(e) => update("similarity_threshold", Number(e.target.value))}
                />
              </label>
            </div>
          </section>

          <div className="savebar"><button className="button primary" type="submit">Save configuration</button></div>
        </form>

        <aside className="preview" aria-label="Persona preview">
          <div className="preview-head">
            <span className="avatar" aria-hidden="true">{initial}</span>
            <div>
              <strong>{config.bot_name || "Your bot"}</strong>
              <span>{config.company_name || "Your company"}</span>
            </div>
          </div>
          <div style={{ display: "grid", gap: 10 }}>
            <div className={`bubble assistant ${config.greeting ? "" : "placeholder"}`}>{config.greeting || "Your greeting appears here."}</div>
            <div className="bubble user">Can you tell me about the weather today?</div>
            <div className={`bubble assistant ${config.out_of_scope_reply ? "" : "placeholder"}`}>{config.out_of_scope_reply || "Your out-of-scope reply appears here."}</div>
          </div>
          <p className="preview-note">Preview of how your wording reads. Replies to real questions come from your documents.</p>
        </aside>
      </div>
    </div>
  );
}
