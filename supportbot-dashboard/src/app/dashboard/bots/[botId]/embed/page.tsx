"use client";

import Link from "next/link";
import { use, useEffect, useMemo, useState } from "react";
import { API_BASE_URL } from "@/lib/api";
import { PageHead } from "@/components/ui";

function escapeAttribute(value: string) {
  return value.replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
}

export default function BotEmbedPage({ params }: { params: Promise<{ botId: string }> }) {
  const { botId } = use(params);
  const [siteOrigin, setSiteOrigin] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [title, setTitle] = useState("Help Center");
  const [greeting, setGreeting] = useState("Hi! How can we help you today?");
  const [color, setColor] = useState("#1769e0");
  const [position, setPosition] = useState("bottom-right");
  const [copied, setCopied] = useState(false);

  useEffect(() => setSiteOrigin(window.location.origin), []);

  const snippet = useMemo(() => {
    const key = apiKey.trim() || "YOUR_PUBLIC_API_KEY";
    return `<script
  src="${escapeAttribute(siteOrigin || "https://YOUR_SUPPORTBOT_DASHBOARD")}/supportbot-widget.js"
  data-api-base-url="${escapeAttribute(API_BASE_URL)}"
  data-bot-id="${escapeAttribute(botId)}"
  data-api-key="${escapeAttribute(key)}"
  data-title="${escapeAttribute(title)}"
  data-greeting="${escapeAttribute(greeting)}"
  data-color="${escapeAttribute(color)}"
  data-position="${position}"
  defer
></script>`;
  }, [apiKey, botId, color, greeting, position, siteOrigin, title]);

  async function copySnippet() {
    try {
      await navigator.clipboard.writeText(snippet);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      setCopied(false);
    }
  }

  return (
    <div className="embed-page">
      <PageHead
        title="Embed chat widget"
        crumbs={[{ href: "/dashboard/bots", label: "Bots" }, { href: `/dashboard/bots/${botId}`, label: "Bot" }, { label: "Embed" }]}
      />
      <p className="embed-lede">Add a floating SupportBot chat to any website. It runs as a small standalone script, so it works with React, Vue, WordPress, Shopify, and plain HTML.</p>

      <div className="embed-layout">
        <section className="embed-config panel form" aria-labelledby="embed-config-title">
          <div>
            <h2 id="embed-config-title">Configure your widget</h2>
            <p>Set up the appearance and connect a public API key for this bot.</p>
          </div>
          <label>Bot ID<input value={botId} readOnly /></label>
          <label>Public API key<input type="password" value={apiKey} onChange={(event) => setApiKey(event.target.value)} placeholder="Paste a bot key from API keys" autoComplete="off" /></label>
          <label>Launcher title<input value={title} maxLength={80} onChange={(event) => setTitle(event.target.value)} /></label>
          <label>Welcome message<input value={greeting} maxLength={240} onChange={(event) => setGreeting(event.target.value)} /></label>
          <div className="embed-options">
            <label>Brand color<span className="embed-color-field"><input type="color" value={color} onChange={(event) => setColor(event.target.value)} /><code>{color}</code></span></label>
            <label>Position<select value={position} onChange={(event) => setPosition(event.target.value)}><option value="bottom-right">Bottom right</option><option value="bottom-left">Bottom left</option></select></label>
          </div>
          <p className="embed-key-note">This is a public browser key. Create one on the <Link href={`/dashboard/bots/${botId}/api-keys`}>API keys page</Link> and set its allowed origin to the website where you will install this widget. The key appears in page source and should only be allowed on trusted domains.</p>
        </section>

        <section className="embed-install" aria-labelledby="embed-install-title">
          <div className="embed-install-head">
            <div><h2 id="embed-install-title">Install the widget</h2><p>Paste this snippet near the end of your website’s HTML, before <code>&lt;/body&gt;</code>.</p></div>
            <button className="button primary small" type="button" onClick={copySnippet}>{copied ? "Copied" : "Copy snippet"}</button>
          </div>
          <pre className="embed-code"><code>{snippet}</code></pre>
          <div className="embed-steps">
            <h3>How to add it</h3>
            <ol>
              <li>Create a bot API key and allow the exact origin of your website, such as <code>https://www.example.com</code>.</li>
              <li>Paste the key into the field above and copy the generated snippet.</li>
              <li>Add the snippet to your site and publish. The chat launcher will appear in the selected corner.</li>
            </ol>
          </div>
          <div className="embed-note"><strong>Framework friendly</strong><span>The widget is isolated in a Shadow DOM and has no React or CSS dependencies. Use the same script tag in any site builder or frontend framework.</span></div>
        </section>
      </div>
    </div>
  );
}
