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
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (!token) return;
    apiRequest<{ conversations: Conversation[] }>(`/v1/admin/bots/${botId}/conversations?limit=20&offset=0`, token)
      .then((payload) => setConversations(payload.conversations ?? []))
      .catch((err) => setError(err instanceof Error ? err.message : "Unable to load conversations"))
      .finally(() => setLoading(false));
  }, [token, botId]);
  if (error) return <Notice type="error" message={error} />;
  if (loading) return <Loading />;
  return (
    <div>
      <PageHead
        title="Conversations"
        crumbs={[{ href: "/dashboard/bots", label: "Bots" }, { href: `/dashboard/bots/${botId}`, label: botName || "Bot" }, { label: "Conversations" }]}
      />
      {conversations.length === 0 ? (
        <EmptyState title="No conversations">Customer sessions will appear here.</EmptyState>
      ) : (
        <div className="ledger">
          {conversations.map((conversation) => (
            <Link className="ledger-row" key={conversation.id} href={`/dashboard/bots/${botId}/conversations/${conversation.id}`}>
              <div className="ledger-title mono">{conversation.session_id}</div>
              <span className="ledger-meta">Started {new Date(conversation.created_at).toLocaleString()}</span>
              <span />
              <RoundArrow />
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
