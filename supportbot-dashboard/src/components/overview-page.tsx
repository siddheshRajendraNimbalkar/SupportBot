"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Bot, DocumentItem, ApiKeyItem, Conversation } from "@/lib/types";
import { EmptyState, Loading, Notice, PageHead, RoundArrow } from "@/components/ui";
import { Plus, Spark } from "@/components/icons";

type RecentConversation = Conversation & { botId: string; botName: string };

function CountUp({ value }: { value: number }) {
  const [shown, setShown] = useState(0);
  useEffect(() => {
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    let raf = 0;
    if (reduce || value === 0) {
      raf = requestAnimationFrame(() => setShown(value));
      return () => cancelAnimationFrame(raf);
    }
    const start = performance.now();
    const duration = 1100;
    const tick = (now: number) => {
      const t = Math.min(1, (now - start) / duration);
      setShown(Math.round(value * (t === 1 ? 1 : 1 - Math.pow(2, -10 * t))));
      if (t < 1) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [value]);
  return <>{shown}</>;
}

function greeting() {
  const hour = new Date().getHours();
  if (hour < 5) return "Still up";
  if (hour < 12) return "Good morning";
  if (hour < 18) return "Good afternoon";
  return "Good evening";
}

export default function OverviewPageClient() {
  const { token, user } = useAuth();
  const [bots, setBots] = useState<Bot[]>([]);
  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [keys, setKeys] = useState<ApiKeyItem[]>([]);
  const [conversations, setConversations] = useState<RecentConversation[]>([]);
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    if (!token) return;
    (async () => {
      try {
        const botPayload = await apiRequest<{ bots: Bot[] }>("/v1/admin/bots?limit=100&offset=0", token);
        const botList = botPayload.bots ?? [];
        setBots(botList);
        const perBot = await Promise.all(botList.map(async (bot) => {
          const [docs, apiKeys, convs] = await Promise.all([
            apiRequest<{ documents: DocumentItem[] }>(`/v1/admin/bots/${bot.id}/documents?limit=100&offset=0`, token),
            apiRequest<{ api_keys: ApiKeyItem[] }>(`/v1/admin/bots/${bot.id}/api-keys`, token),
            apiRequest<{ conversations: Conversation[] }>(`/v1/admin/bots/${bot.id}/conversations?limit=5&offset=0`, token),
          ]);
          return {
            docs: docs.documents ?? [],
            keys: apiKeys.api_keys ?? [],
            convs: (convs.conversations ?? []).map((c) => ({ ...c, botId: bot.id, botName: bot.name })),
          };
        }));
        setDocuments(perBot.flatMap((item) => item.docs));
        setKeys(perBot.flatMap((item) => item.keys));
        setConversations(perBot.flatMap((item) => item.convs).sort((a, b) => b.created_at.localeCompare(a.created_at)).slice(0, 5));
        setLoaded(true);
      } catch (err) {
        setError(err instanceof Error ? err.message : "Unable to load dashboard data.");
      }
    })();
  }, [token]);

  if (!token) return null;
  if (error) return <Notice type="error" message={error} />;
  if (!loaded) return <Loading />;

  const processing = documents.filter((document) => document.status === "pending" || document.status === "processing").length;
  const repeats = Math.max(1, Math.ceil(6 / Math.max(bots.length, 1)));
  const marqueeNames = Array.from({ length: repeats }, () => bots).flat();

  return (
    <div>
      <PageHead
        title={<>{greeting()},<br />{user?.username ?? "there"}.</>}
        aside={<Link className="button primary" href="/dashboard/bots/new"><Plus size={16} /> Create bot</Link>}
      />

      {bots.length === 0 ? (
        <section className="first-run">
          <div>
            <h2>Let’s build your first bot.</h2>
            <p>It takes a few minutes. Your bot only answers from the documents you give it.</p>
            <Link className="button primary" href="/dashboard/bots/new">Create your first bot</Link>
          </div>
          <ol className="steps">
            <li><div><strong>Create a bot</strong><span>Give it a name and a short description.</span></div></li>
            <li><div><strong>Upload documents</strong><span>PDF, Markdown, or TXT files.</span></div></li>
            <li><div><strong>Create an API key</strong><span>Use it to embed the bot on your site.</span></div></li>
          </ol>
        </section>
      ) : (
        <>
          <div className="marquee" aria-hidden="true">
            <div className="marquee-track">
              {[0, 1].map((group) => (
                <div className="marquee-group" key={group}>
                  {marqueeNames.map((bot, i) => (
                    <span className="marquee-item" key={`${bot.id}-${i}`}>
                      {bot.name}
                      <Spark size={30} />
                    </span>
                  ))}
                </div>
              ))}
            </div>
          </div>

          <div className="stats">
            <div className="stat"><strong><CountUp value={bots.length} /></strong><span>Bots</span></div>
            <div className="stat"><strong><CountUp value={documents.length} /></strong><span>Documents</span></div>
            <div className="stat">
              <strong><CountUp value={processing} /></strong>
              <span>{processing > 0 ? <i className="pulse" aria-hidden="true" /> : null}Processing</span>
            </div>
            <div className="stat"><strong><CountUp value={keys.length} /></strong><span>API keys</span></div>
          </div>

          <div className="section-heading"><h2>Recent conversations</h2></div>
          {conversations.length === 0 ? (
            <EmptyState title="No conversations yet">
              Conversations show up here once a customer starts chatting. Try the playground to send the first one.
            </EmptyState>
          ) : (
            <div className="ledger">
              {conversations.map((conversation) => (
                <Link
                  className="ledger-row"
                  key={conversation.id}
                  href={`/dashboard/bots/${conversation.botId}/conversations/${conversation.id}`}
                >
                  <div>
                    <div className="ledger-title mono">{conversation.session_id}</div>
                    <div className="ledger-sub">{conversation.botName}</div>
                  </div>
                  <span className="ledger-meta">{new Date(conversation.created_at).toLocaleString()}</span>
                  <span />
                  <RoundArrow />
                </Link>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
}
