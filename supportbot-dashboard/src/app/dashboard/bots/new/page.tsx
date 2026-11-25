"use client";

import { useRouter } from "next/navigation";
import { FormEvent, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Bot } from "@/lib/types";
import { Notice, PageHead } from "@/components/ui";

export default function NewBotPage() {
  const { token } = useAuth();
  const router = useRouter();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!token) return;
    if (!name.trim()) { setError("Bot name is required."); return; }
    setSubmitting(true);
    setError("");
    try {
      const bot = await apiRequest<Bot>("/v1/admin/bots", token, {
        method: "POST",
        body: JSON.stringify({ name: name.trim(), description: description.trim() }),
      });
      router.push(`/dashboard/bots/${bot.id}`);
      router.refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to create the bot.");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div>
      <PageHead title="Create a bot" crumbs={[{ href: "/dashboard/bots", label: "Bots" }, { label: "New" }]} />
      <div className="settings-layout">
        <form className="panel form" onSubmit={submit}>
          {error ? <Notice type="error" message={error} /> : null}
          <label htmlFor="name">
            Bot name
            <input id="name" value={name} onChange={(event) => setName(event.target.value)} maxLength={120} required placeholder="Billing helper" />
          </label>
          <label htmlFor="description">
            Description
            <textarea id="description" value={description} onChange={(event) => setDescription(event.target.value)} maxLength={1000} rows={5} placeholder="Answers questions about invoices, refunds and plan changes." />
            <small>Only you see this. It helps you tell bots apart.</small>
          </label>
          <div className="action-row">
            <button className="button primary" type="submit" disabled={submitting}>{submitting ? "Creating…" : "Create bot"}</button>
          </div>
        </form>
        <aside className="first-run" style={{ gridTemplateColumns: "1fr" }}>
          <h2 style={{ fontSize: "clamp(2rem, 3.4vw, 3rem)" }}>What happens next</h2>
          <ol className="steps">
            <li><div><strong>Upload documents</strong><span>The bot only answers from these.</span></div></li>
            <li><div><strong>Set the persona</strong><span>Name, tone and what to say when it doesn’t know.</span></div></li>
            <li><div><strong>Create an API key</strong><span>Embed the bot on your own site.</span></div></li>
          </ol>
        </aside>
      </div>
    </div>
  );
}
