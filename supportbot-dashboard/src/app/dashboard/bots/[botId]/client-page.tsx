"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { use, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Bot } from "@/lib/types";
import { Loading, Notice, PageHead, RoundArrow, StatusPill } from "@/components/ui";
import { PagesArt } from "@/components/icons";

export default function BotDetailPage({ params }: { params: Promise<{ botId: string }> }) {
  const { botId } = use(params);
  const { token } = useAuth();
  const router = useRouter();
  const [bot, setBot] = useState<Bot | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => {
    if (!token) return;
    apiRequest<Bot>(`/v1/admin/bots/${botId}`, token)
      .then(setBot)
      .catch((err) => setError(err instanceof Error ? err.message : "Unable to load bot"));
  }, [token, botId]);
  if (error && !bot) return <Notice type="error" message={error} />;
  if (!bot) return <Loading />;
  return (
    <div>
      <PageHead
        title={bot.name}
        crumbs={[{ href: "/dashboard/bots", label: "Bots" }, { label: bot.name }]}
        aside={<StatusPill status={bot.status} />}
      />

      <div className="bento">
        <Link className="tile cobalt tile-docs" href={`/dashboard/bots/${botId}/documents`}>
          <PagesArt />
          <div style={{ marginTop: "auto" }} />
          <div className="tile-foot">
            <div><h3>Documents</h3><p>Upload the files your bot answers from.</p></div>
            <RoundArrow />
          </div>
        </Link>
        <Link className="tile blush tile-persona" href={`/dashboard/bots/${botId}/settings`}>
          <div className="tile-foot" style={{ marginTop: "auto" }}>
            <div><h3>Persona</h3><p>Name, tone and what to do when it doesn’t know.</p></div>
            <RoundArrow />
          </div>
        </Link>
        <Link className="tile ink tile-keys" href={`/dashboard/bots/${botId}/api-keys`}>
          <div className="tile-foot" style={{ marginTop: "auto" }}>
            <div><h3>API keys</h3><p>Create and revoke public keys.</p></div>
            <RoundArrow />
          </div>
        </Link>
        <Link className="tile mint tile-convs" href={`/dashboard/bots/${botId}/conversations`}>
          <div className="tile-foot" style={{ marginTop: "auto" }}>
            <div><h3>Conversations</h3><p>Read what customers asked and how the bot replied.</p></div>
            <RoundArrow />
          </div>
        </Link>
      </div>

      {notice ? <Notice type="success" message={notice} /> : null}
      {error ? <Notice type="error" message={error} /> : null}

      <section className="split">
        <div className="split-copy">
          <h2>Details</h2>
          <p>Rename the bot or change its description. Neither is shown to customers.</p>
        </div>
        <form className="panel form" onSubmit={async (event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          if (!token) return;
          setError("");
          try {
            const updated = await apiRequest<Bot>(`/v1/admin/bots/${botId}`, token, {
              method: "PATCH",
              body: JSON.stringify({ name: String(form.get("name")), description: String(form.get("description")) }),
            });
            setBot(updated);
            setNotice("Bot details saved.");
          } catch (err) {
            setNotice("");
            setError(err instanceof Error ? err.message : "Unable to update bot");
          }
        }}>
          <label>Bot name<input name="name" defaultValue={bot.name} maxLength={120} /></label>
          <label>Description<textarea name="description" defaultValue={bot.description} maxLength={1000} rows={3} /></label>
          <div className="action-row">
            <button className="button primary" type="submit">Save details</button>
          </div>
        </form>
      </section>

      <section className="split">
        <div className="split-copy">
          <h2>Delete this bot</h2>
          <p>Removes the bot and its related records. This can’t be undone.</p>
        </div>
        <div>
          <button className="button danger" type="button" onClick={async () => {
            if (!token || !window.confirm("Permanently delete this bot and related records?")) return;
            try {
              await apiRequest(`/v1/admin/bots/${botId}`, token, { method: "DELETE" });
              router.push("/dashboard/bots");
            } catch (err) {
              setError(err instanceof Error ? err.message : "Unable to delete bot");
            }
          }}>Delete bot</button>
        </div>
      </section>
    </div>
  );
}
