import type { Metadata } from "next";
import Link from "next/link";
import { CopyCodeButton } from "./copy-code";

export const metadata: Metadata = {
  title: "Widget docs | SupportBot",
  description: "Install and customize the SupportBot chat widget on any website.",
};

const widgetCode = `<script
  src="https://YOUR_SUPPORTBOT_DASHBOARD/supportbot-widget.js"
  data-api-base-url="https://YOUR_SUPPORTBOT_API"
  data-bot-id="YOUR_BOT_ID"
  data-api-key="YOUR_PUBLIC_API_KEY"
  data-title="Help Center"
  data-greeting="Hi! How can we help you today?"
  data-color="#1769e0"
  data-position="bottom-right"
  defer
></script>`;

const reactCode = `import Script from "next/script";

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        {children}
      <Script
        src="https://YOUR_SUPPORTBOT_DASHBOARD/supportbot-widget.js"
        data-api-base-url="https://YOUR_SUPPORTBOT_API"
        data-bot-id="YOUR_BOT_ID"
        data-api-key="YOUR_PUBLIC_API_KEY"
        strategy="afterInteractive"
      />
      </body>
    </html>
  );
}`;

export default function DocsPage() {
  return (
    <main className="docs-page">
      <header className="docs-header">
        <Link className="docs-brand" href="/">SupportBot</Link>
        <nav aria-label="Documentation navigation">
          <a href="#quick-start">Quick start</a>
          <a href="#configuration">Configuration</a>
          <Link href="/login">Dashboard</Link>
        </nav>
      </header>

      <div className="docs-layout">
        <aside className="docs-sidebar" aria-label="On this page">
          <strong>Widget</strong>
          <a href="#quick-start">Quick start</a>
          <a href="#frameworks">Frameworks</a>
          <a href="#configuration">Configuration</a>
          <a href="#security">API key and security</a>
          <a href="#troubleshooting">Troubleshooting</a>
        </aside>

        <article className="docs-content">
          <div className="docs-eyebrow">SUPPORTBOT DOCS / WIDGET</div>
          <h1>Add SupportBot to your website</h1>
          <p className="docs-intro">Install a small script to add a floating, branded support chat to your website. The widget works with plain HTML, React, Vue, WordPress, Shopify, and other site builders.</p>

          <section id="quick-start" className="docs-section">
            <h2>Quick start</h2>
            <ol className="docs-steps">
              <li><span><strong>Create a bot API key.</strong> In the dashboard, open your bot’s API Keys page and create a key for browser use.</span></li>
              <li><span><strong>Allow your website origin.</strong> Add the exact site origin, for example <code>https://www.example.com</code>. Include the scheme and any subdomain.</span></li>
              <li><span><strong>Add the script.</strong> Replace the placeholders below, then paste the snippet before <code>&lt;/body&gt;</code> in your site template.</span></li>
            </ol>
            <div className="docs-code-title"><span>HTML</span><CopyCodeButton code={widgetCode} /></div>
            <pre className="docs-code"><code>{widgetCode}</code></pre>
            <p className="docs-muted">Get your bot ID and create a key in the <Link href="/login">SupportBot dashboard</Link>. The widget script is served from your SupportBot dashboard URL, while chat requests go to your API URL.</p>
          </section>

          <section id="frameworks" className="docs-section">
            <h2>Frameworks and site builders</h2>
            <p>The widget is a standalone JavaScript file and does not require an npm package, React, or a CSS framework. Add the same script tag to the global HTML layout or site-wide footer injection area in your platform.</p>
            <h3>React</h3>
            <p>For React and Next.js, add the script once in your shared page shell. In Next.js, use <code>next/script</code> with <code>strategy="afterInteractive"</code> and render it inside the document body, as shown here. Do not place it between <code>&lt;html&gt;</code> and <code>&lt;body&gt;</code>.</p>
            <div className="docs-code-title"><span>Next.js root layout</span><CopyCodeButton code={reactCode} /></div>
            <pre className="docs-code"><code>{reactCode}</code></pre>
            <h3>WordPress, Shopify, and other builders</h3>
            <p>Paste the HTML snippet into the platform’s custom code, theme layout, or footer script area. If the platform provides a field for scripts, use the full script tag including its data attributes.</p>
          </section>

          <section id="configuration" className="docs-section">
            <h2>Configuration</h2>
            <p>Customize the widget by changing the script’s <code>data-*</code> attributes.</p>
            <div className="docs-table-wrap"><table className="docs-table"><thead><tr><th>Attribute</th><th>Required</th><th>Description</th></tr></thead><tbody>
              <tr><td><code>data-api-base-url</code></td><td>Yes</td><td>Base URL for your SupportBot API, without a trailing slash.</td></tr>
              <tr><td><code>data-bot-id</code></td><td>Yes</td><td>The bot that should answer chats.</td></tr>
              <tr><td><code>data-api-key</code></td><td>Yes</td><td>Public API key allowed to call the API from your website origin.</td></tr>
              <tr><td><code>data-title</code></td><td>No</td><td>Launcher and chat header title. Defaults to “Help Center”.</td></tr>
              <tr><td><code>data-greeting</code></td><td>No</td><td>First message shown when a visitor opens chat.</td></tr>
              <tr><td><code>data-color</code></td><td>No</td><td>Launcher and header color as a hex value, for example <code>#1769e0</code>.</td></tr>
              <tr><td><code>data-position</code></td><td>No</td><td><code>bottom-right</code> (default) or <code>bottom-left</code>.</td></tr>
            </tbody></table></div>
            <p>You can generate a ready-to-copy snippet with the visual configuration controls on your bot’s <Link href="/login">Embed page</Link>.</p>
          </section>

          <section id="security" className="docs-section docs-callout">
            <h2>API key and security</h2>
            <p>A key used by a browser is visible in the page source and network requests. This is expected for a public widget key. Restrict its allowed origins to the exact websites that should use it, and create a separate key if you need different origin policies. Never put a private provider key in the script.</p>
          </section>

          <section id="troubleshooting" className="docs-section">
            <h2>Troubleshooting</h2>
            <ul className="docs-bullets">
              <li><strong>The launcher does not appear:</strong> confirm the script URL loads and that the bot ID, API URL, and key are set.</li>
              <li><strong>Chat says the site is not allowed or the preflight has no CORS header:</strong> allow the exact page origin on the API key, including its port. For example, a site at <code>http://localhost:3001</code> needs that exact origin; <code>http://localhost:3000</code> is different.</li>
              <li><strong>Requests still fail after changing the origin:</strong> create a new API key with the correct allowed origin, then replace the key in your script. If the preflight still has no CORS header, restart/rebuild the backend so it is running the current public-route CORS handling.</li>
              <li><strong>Requests fail in the browser:</strong> make sure the API is reachable from the public internet and the key is active.</li>
            </ul>
          </section>
        </article>
      </div>
    </main>
  );
}
