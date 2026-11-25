"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Bot } from "@/lib/types";
import { EmptyState, Loading, Notice, PageHead, RoundArrow, StatusPill } from "@/components/ui";
import { Plus } from "@/components/icons";

export default function BotsPage() {
  const { token } = useAuth();
  const [bots, setBots] = useState<Bot[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (!token) return;
    apiRequest<{ bots: Bot[] }>("/v1/admin/bots?limit=20&offset=0", token)
      .then((payload) => setBots(payload.bots ?? []))
      .catch((err) => setError(err instanceof Error ? err.message : "Unable to load bots"))
      .finally(() => setLoading(false));
  }, [token]);
  if (loading) return <Loading label="Loading bots" />;
  if (error) return <Notice type="error" message={error} />;
  return (
    <div>
      <PageHead
        title="Bots"
        aside={<Link className="button primary" href="/dashboard/bots/new"><Plus size={16} /> Create bot</Link>}
      />
      {bots.length === 0 ? (
        <EmptyState title="No bots yet" action={{ href: "/dashboard/bots/new", label: "Create your first bot" }}>
          A bot answers customer questions from the documents you upload.
        </EmptyState>
      ) : (
        <div className="ledger">
          {bots.map((bot) => (
            <Link className="ledger-row" key={bot.id} href={`/dashboard/bots/${bot.id}`}>
              <div>
                <div className="ledger-title">{bot.name}</div>
                <div className="ledger-sub">{bot.description || "No description"}</div>
              </div>
              <span className="ledger-meta">Created {new Date(bot.created_at).toLocaleDateString()}</span>
              <StatusPill status={bot.status} />
              <RoundArrow />
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
