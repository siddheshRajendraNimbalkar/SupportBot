"use client";

import Link from "next/link";
import { use, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useBotName } from "@/lib/use-bot-name";
import { Conversation } from "@/lib/types";
import { EmptyState, Loading, Notice, PageHead, RoundArrow } from "@/components/ui";

export default function ConversationsPage({ params }: { params: Promise<{ botId: string }> }) {
  const { botId } = use(params);
  const { token } = useAuth();
  const botName = useBotName(botId, token);
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (!token) return;
    let active = true;
    const query = new URLSearchParams({ limit: "20", offset: String(page * 20), q: search });
    apiRequest<{ conversations: Conversation[]; total: number }>(`/v1/admin/bots/${botId}/conversations?${query}`, token)
      .then((payload) => { if (active) { setConversations(payload.conversations ?? []); setTotal(payload.total ?? 0); } })
      .catch((err) => setError(err instanceof Error ? err.message : "Unable to load conversations"))
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [token, botId, page, search]);
  useEffect(() => setPage(0), [search]);
  if (error) return <Notice type="error" message={error} />;
  if (loading) return <Loading />;
  return (
    <div>
      <PageHead
        title="Conversations"
        crumbs={[{ href: "/dashboard/bots", label: "Bots" }, { href: `/dashboard/bots/${botId}`, label: botName || "Bot" }, { label: "Conversations" }]}
      />
      <div className="conversation-tools">
        <label>Search conversations<input value={search} onChange={(event) => { setLoading(true); setSearch(event.target.value); }} placeholder="Search questions or session IDs" /></label>
      </div>
      {conversations.length === 0 ? (
        <EmptyState title={search ? "No matching conversations" : "No conversations"}>{search ? "Try another search." : "Customer sessions will appear here."}</EmptyState>
      ) : (
        <div className="ledger">
          {conversations.map((conversation) => (
            <Link className="ledger-row" key={conversation.id} href={`/dashboard/bots/${botId}/conversations/${conversation.id}`}>
              <div>
                <div className="ledger-title mono">{conversation.session_id}</div>
                <div className="ledger-sub conversation-preview">{conversation.preview || "No customer message yet"}</div>
              </div>
              <span className="ledger-meta">Started {new Date(conversation.created_at).toLocaleString()}</span>
              <span />
              <RoundArrow />
            </Link>
          ))}
        </div>
      )}
      {total > 20 ? (
        <nav className="pager" aria-label="Conversation pages">
          <span>{page * 20 + 1}–{Math.min((page + 1) * 20, total)} of {total}</span>
          <div className="action-row">
            <button className="button small" disabled={page === 0} onClick={() => { setLoading(true); setPage((value) => value - 1); }}>Previous</button>
            <button className="button small" disabled={(page + 1) * 20 >= total} onClick={() => { setLoading(true); setPage((value) => value + 1); }}>Next</button>
          </div>
        </nav>
      ) : null}
    </div>
  );
}
