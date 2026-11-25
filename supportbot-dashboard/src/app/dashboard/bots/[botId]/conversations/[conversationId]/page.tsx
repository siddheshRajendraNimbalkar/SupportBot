"use client";

import { use, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useBotName } from "@/lib/use-bot-name";
import { Message } from "@/lib/types";
import { Loading, Notice, PageHead } from "@/components/ui";

const roleLabel: Record<Message["role"], string> = { user: "Customer", assistant: "Bot", system: "System" };

export default function ConversationDetailPage({ params }: { params: Promise<{ botId: string; conversationId: string }> }) {
  const { botId, conversationId } = use(params);
  const { token } = useAuth();
  const botName = useBotName(botId, token);
  const [conversation, setConversation] = useState<{ session_id: string; created_at: string; messages: Message[] } | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!token) return;
    apiRequest<{ session_id: string; created_at: string; messages: Message[] }>(
      `/v1/admin/bots/${botId}/conversations/${conversationId}?limit=100&offset=0`,
      token,
    ).then(setConversation).catch((err) => setError(err instanceof Error ? err.message : "Unable to load conversation"));
  }, [token, botId, conversationId]);
  if (error) return <Notice type="error" message={error} />;
  if (!conversation) return <Loading />;
  return (
    <div>
      <PageHead
        title={<span style={{ fontFamily: "var(--mono)", fontStretch: "100%", fontSize: "0.5em", letterSpacing: "-0.03em", fontWeight: 600 }}>{conversation.session_id}</span>}
        crumbs={[
          { href: "/dashboard/bots", label: "Bots" },
          { href: `/dashboard/bots/${botId}`, label: botName || "Bot" },
          { href: `/dashboard/bots/${botId}/conversations`, label: "Conversations" },
          { label: "Transcript" },
        ]}
      />
      <div className="transcript">
        {conversation.messages.map((message) => (
          <article className={`msg ${message.role}`} key={message.id}>
            <div className={`bubble ${message.role}`}>{message.content}</div>
            <div className="msg-meta">
              <b>{roleLabel[message.role] ?? message.role}</b>
              <time dateTime={message.created_at}>{new Date(message.created_at).toLocaleString()}</time>
            </div>
          </article>
        ))}
      </div>
    </div>
  );
}
