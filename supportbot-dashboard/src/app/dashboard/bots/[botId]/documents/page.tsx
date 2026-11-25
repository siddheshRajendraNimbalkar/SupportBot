"use client";

import { use, useCallback, useEffect, useState } from "react";
import { apiRequest } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useBotName } from "@/lib/use-bot-name";
import { DocumentItem } from "@/lib/types";
import { EmptyState, Notice, PageHead, StatusPill } from "@/components/ui";
import { Upload } from "@/components/icons";

export default function DocumentsPage({ params }: { params: Promise<{ botId: string }> }) {
  const { botId } = use(params);
  const { token } = useAuth();
  const botName = useBotName(botId, token);
  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const [version, setVersion] = useState(0);
  const reload = useCallback(() => setVersion((v) => v + 1), []);

  useEffect(() => {
    if (!token) return;
    let active = true;
    apiRequest<{ documents: DocumentItem[] }>(`/v1/admin/bots/${botId}/documents?limit=100&offset=0`, token)
      .then((payload) => { if (active) setDocuments(payload.documents ?? []); })
      .catch((err) => { if (active) setError(err instanceof Error ? err.message : "Unable to load documents"); })
      .finally(() => { if (active) setLoaded(true); });
    return () => { active = false; };
  }, [token, botId, version]);

  useEffect(() => {
    if (!documents.some((document) => document.status === "pending" || document.status === "processing")) return;
    const timer = window.setInterval(reload, 5000);
    return () => window.clearInterval(timer);
  }, [documents, reload]);

  const upload = async (file?: File) => {
    if (!file || !token) return;
    const extension = file.name.toLowerCase().split(".").pop();
    if (!["pdf", "md", "txt"].includes(extension ?? "")) {
      setNotice("");
      setError("Only PDF, Markdown, and TXT files are supported.");
      return;
    }
    if (file.size > 5 * 1024 * 1024) {
      setNotice("");
      setError("The upload limit is 5 MB.");
      return;
    }
    setError("");
    const form = new FormData();
    form.append("file", file);
    try {
      await apiRequest(`/v1/admin/bots/${botId}/documents`, token, { method: "POST", body: form });
      setNotice("Document uploaded and registered as pending.");
      reload();
    } catch (err) { setNotice(""); setError(err instanceof Error ? err.message : "Upload failed"); }
  };

  const remove = async (documentId: string) => {
    if (!token || !window.confirm("Delete this document and its chunks?")) return;
    try {
      await apiRequest(`/v1/admin/bots/${botId}/documents/${documentId}`, token, { method: "DELETE" });
      setNotice("Document deleted.");
      reload();
    } catch (err) { setNotice(""); setError(err instanceof Error ? err.message : "Unable to delete document"); }
  };

  return (
    <div>
      <PageHead
        title="Documents"
        crumbs={[{ href: "/dashboard/bots", label: "Bots" }, { href: `/dashboard/bots/${botId}`, label: botName || "Bot" }, { label: "Documents" }]}
      />
      {error ? <Notice type="error" message={error} /> : null}
      {notice ? <Notice type="success" message={notice} /> : null}

      <label
        className={`dropzone ${dragging ? "over" : ""}`}
        onDragOver={(event) => { event.preventDefault(); setDragging(true); }}
        onDragLeave={() => setDragging(false)}
        onDrop={(event) => {
          event.preventDefault();
          setDragging(false);
          void upload(event.dataTransfer.files?.[0]);
        }}
      >
        <input
          type="file"
          accept=".pdf,.md,.txt"
          onChange={(event) => {
            void upload(event.target.files?.[0]);
            event.target.value = "";
          }}
        />
        <span className="drop-icon"><Upload /></span>
        <strong>{documents.length ? "Upload another document" : "Drop a document here"}</strong>
        <span>or click to choose. PDF, Markdown or TXT · 5 MB maximum · PDF up to 20 pages</span>
      </label>

      {documents.length ? (
        <div className="ledger">
          {documents.map((document) => {
            const busy = document.status === "pending" || document.status === "processing";
            return (
              <div className="ledger-row" key={document.id}>
                <div>
                  <div className="ledger-title">{document.filename}</div>
                  {document.error ? <div className="ledger-error">{document.error}</div> : null}
                </div>
                <span className="ledger-meta">{new Date(document.created_at).toLocaleString()}</span>
                <StatusPill status={document.status} />
                <button className="button danger small" onClick={() => void remove(document.id)}>Delete</button>
                {busy ? <span className="shimmer" aria-hidden="true" /> : null}
              </div>
            );
          })}
        </div>
      ) : loaded && !error ? (
        <EmptyState title="No documents yet">Your bot has nothing to answer from until you upload a document.</EmptyState>
      ) : null}
    </div>
  );
}
