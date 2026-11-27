"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { use, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Bot, BotReplyStats } from "@/lib/types";
import { Loading, Notice, PageHead, RoundArrow, StatusPill } from "@/components/ui";
import { PagesArt } from "@/components/icons";

export default function BotDetailPage({ params }: { params: Promise<{ botId: string }> }) {
  const { botId } = use(params);
  const { token } = useAuth();
  const router = useRouter();
  const [bot, setBot] = useState<Bot | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [stats, setStats] = useState<BotReplyStats | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleteName, setDeleteName] = useState("");
  const [clearingCache, setClearingCache] = useState(false);
  useEffect(() => {
    if (!token) return;
    apiRequest<Bot>(`/v1/admin/bots/${botId}`, token)
      .then(setBot)
      .catch((err) => setError(err instanceof Error ? err.message : "Unable to load bot"));
  }, [token, botId]);
  useEffect(() => {
    if (!token) return;
    apiRequest<BotReplyStats>(`/v1/admin/bots/${botId}/stats`, token)
      .then(setStats)
      .catch((err) => setError(err instanceof Error ? err.message : "Unable to load bot reply stats"));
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

      <section className="embed-promo">
        <div><h2>Put this bot on your website</h2><p>Copy a small widget snippet and add customer support chat to any site.</p></div>
        <Link className="button primary" href={`/dashboard/bots/${botId}/embed`}>Configure embed</Link>
      </section>

      {notice ? <Notice type="success" message={notice} /> : null}
      {error ? <Notice type="error" message={error} /> : null}

      <section className="bot-insights">
        <div className="section-heading"><h2>Reply insights</h2><span>Based on saved conversation replies</span></div>
        <div className="reply-stats">
          <div className="reply-stat"><strong>{stats?.answered ?? "—"}</strong><span>LLM answers</span></div>
          <div className="reply-stat"><strong>{stats?.cached ?? "—"}</strong><span>Cached answers</span></div>
          <div className="reply-stat"><strong>{stats?.fallback ?? "—"}</strong><span>Fallbacks</span></div>
          <div className="reply-stat"><strong>{stats?.greetings ?? "—"}</strong><span>Greetings</span></div>
        </div>
        <div className="unanswered-panel">
          <h3>Unanswered questions</h3>
          <p>Fallback replies show where customers asked for information your documents may not cover.</p>
          {!stats ? <Loading label="Loading reply insights" /> : stats.unanswered_questions.length === 0 ? (
            <p className="ledger-sub">No fallback questions yet.</p>
          ) : (
            <ul className="unanswered-list">
              {stats.unanswered_questions.map((item, index) => (
                <li key={`${item.conversation_id}-${index}`}>
                  <Link href={`/dashboard/bots/${botId}/conversations/${item.conversation_id}`}>{item.question}</Link>
                  <small>{item.session_id} · {new Date(item.created_at).toLocaleString()}</small>
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      <section className="cache-controls">
        <div><h2>Answer cache</h2><p>Remove saved answers for this bot. New answers will repopulate the cache.</p></div>
        <button className="button" type="button" disabled={clearingCache} onClick={async () => {
          if (!token) return;
          setClearingCache(true);
          setError("");
          setNotice("");
          try {
            await apiRequest(`/v1/admin/bots/${botId}/cache`, token, { method: "DELETE" });
            setNotice("Bot cache cleared.");
          } catch (err) {
            setError(err instanceof Error ? err.message : "Unable to clear the cache");
          } finally {
            setClearingCache(false);
          }
        }}>{clearingCache ? "Clearing…" : "Clear cache"}</button>
      </section>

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
          <p>Removes the bot and its related records. This can’t be undone. Type the bot name to confirm.</p>
        </div>
        <div>
          {!deleteOpen ? <button className="button danger" type="button" onClick={() => setDeleteOpen(true)}>Delete bot</button> : (
            <div className="delete-confirm panel form">
              <label>Type <strong>{bot.name}</strong> to confirm<input value={deleteName} onChange={(event) => setDeleteName(event.target.value)} /></label>
              <div className="action-row">
                <button className="button" type="button" onClick={() => { setDeleteName(""); setDeleteOpen(false); }}>Cancel</button>
                <button className="button danger" type="button" disabled={deleteName !== bot.name} onClick={async () => {
                  if (!token || deleteName !== bot.name) return;
                  try {
                    await apiRequest(`/v1/admin/bots/${botId}`, token, { method: "DELETE" });
                    router.push("/dashboard/bots");
                  } catch (err) {
                    setError(err instanceof Error ? err.message : "Unable to delete bot");
                  }
                }}>Permanently delete</button>
              </div>
            </div>
          )}
        </div>
      </section>
    </div>
  );
}
