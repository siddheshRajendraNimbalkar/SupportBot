"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { API_BASE_URL, ApiError, apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Bot } from "@/lib/types";
import { ArrowLeft, Arrow } from "@/components/icons";
import { StatusPill } from "@/components/ui";

interface Source {
  document: string;
  page?: number | null;
}

interface ChatMessage {
  role: "user" | "assistant";
  content: string;
  sources?: Source[];
  replyType?: string;
  durationMs?: number;
}

const SESSION_ID = "demo-" + Math.random().toString(36).slice(2, 10);

export default function DemoPage() {
  const { token } = useAuth();
  const [bots, setBots] = useState<Bot[]>([]);
  const [botId, setBotId] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const bottomRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!token) return;
    apiRequest<{ bots: Bot[] }>("/v1/admin/bots?limit=50&offset=0", token)
      .then((p) => {
        const list = p.bots ?? [];
        setBots(list);
        if (list.length > 0) setBotId(list[0].id);
      })
      .catch(() => {});
  }, [token]);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages, loading]);

  async function send() {
    const text = input.trim();
    if (!text || !botId || !apiKey || loading) return;
    setInput("");
    setError("");
    setMessages((prev) => [...prev, { role: "user", content: text }]);
    setLoading(true);
    const t0 = performance.now();
    try {
      const res = await fetch(`${API_BASE_URL}/v1/bots/${botId}/chat`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-API-Key": apiKey },
        body: JSON.stringify({ session_id: SESSION_ID, message: text }),
      });
      if (!res.ok) {
        let code = "error";
        try {
          code = ((await res.json()) as { error?: { code?: string } }).error?.code ?? code;
        } catch {}
        if (code === "origin_not_allowed") {
          throw new Error(`This API key does not allow ${window.location.origin}. Add this origin to the key’s Allowed origins on the bot’s API keys page, then try again.`);
        }
        throw new ApiError(res.status, code);
      }
      const durationMs = Math.round(performance.now() - t0);
      const data = (await res.json()) as { reply: string; sources: Source[]; type: string };
      setMessages((prev) => [
        ...prev,
        { role: "assistant", content: data.reply, sources: data.sources ?? [], replyType: data.type, durationMs },
      ]);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Request failed");
    } finally {
      setLoading(false);
    }
  }

  const selectedBot = bots.find((b) => b.id === botId);

  return (
    <div className="demo">
      <aside className="demo-side">
        <Link className="demo-back" href="/dashboard"><ArrowLeft size={16} /> Back to dashboard</Link>
        <h1>Playground</h1>
        <div className="demo-controls">
          <label>
            Bot
            <select
              value={botId}
              onChange={(e) => {
                setBotId(e.target.value);
                setMessages([]);
              }}
            >
              {bots.length === 0 && <option value="">No bots found</option>}
              {bots.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            API key
            <input
              type="password"
              placeholder="Paste a key for this bot"
              value={apiKey}
              onChange={(e) => setApiKey(e.target.value)}
              autoComplete="off"
            />
          </label>
          {selectedBot && (
            <p className="demo-bot-meta">
              <StatusPill status={selectedBot.status} />
              {selectedBot.description ? <span>{selectedBot.description}</span> : null}
            </p>
          )}
        </div>
        <p className="demo-hint">Each reply is tagged with how it was produced, how long it took, and which documents it used.</p>
      </aside>

      <section className="demo-main">
        <div className="demo-chat" aria-live="polite">
          {messages.length === 0 && !loading && (
            <div className="demo-empty">
              Ask your bot something.
              <small>{apiKey ? "Type a question below." : "Paste an API key on the left to begin."}</small>
            </div>
          )}
          {messages.map((msg, i) => (
            <article key={i} className={`demo-turn ${msg.role}`}>
              <div className={`bubble ${msg.role}`}>{msg.content}</div>
              {msg.role === "assistant" && (
                <>
                  <div className="demo-msg-meta">
                    {msg.replyType && (
                      <span className={`demo-reply-type demo-reply-type--${msg.replyType}`}>
                        {msg.replyType === "answer" ? "LLM" : msg.replyType}
                      </span>
                    )}
                    {msg.durationMs !== undefined && <span className="demo-timer">{msg.durationMs}ms</span>}
                  </div>
                  {msg.sources && msg.sources.length > 0 && (
                    <ul className="demo-sources" aria-label="Sources">
                      {msg.sources.map((s, j) => (
                        <li key={j}>
                          {s.document}
                          {s.page != null ? ` · p.${s.page}` : ""}
                        </li>
                      ))}
                    </ul>
                  )}
                </>
              )}
            </article>
          ))}
          {loading && (
            <article className="demo-turn assistant" role="status" aria-label="Bot is replying">
              <div className="bubble assistant typing"><i /><i /><i /></div>
            </article>
          )}
          <div ref={bottomRef} />
        </div>

        <div>
          {error && <div className="notice error" role="alert">{error}</div>}
          <form
            className="composer"
            onSubmit={(e) => {
              e.preventDefault();
              send();
            }}
          >
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder={apiKey ? "Type a message…" : "Add an API key to start"}
              aria-label="Message"
              disabled={!apiKey || !botId}
              maxLength={1000}
              autoFocus
            />
            <button className="button primary" type="submit" disabled={!input.trim() || !apiKey || !botId || loading}>
              Send <Arrow size={16} />
            </button>
          </form>
        </div>
      </section>
    </div>
  );
}
