(() => {
  const script = document.currentScript;
  if (!script) return;

  const config = {
    apiBase: (script.dataset.apiBaseUrl || "").replace(/\/$/, ""),
    botId: script.dataset.botId || "",
    apiKey: script.dataset.apiKey || "",
    title: script.dataset.title || "Help Center",
    greeting: script.dataset.greeting || "Hi! How can we help you today?",
    color: /^#[\da-f]{3,8}$/i.test(script.dataset.color || "") ? script.dataset.color : "#1769e0",
    position: script.dataset.position === "bottom-left" ? "bottom-left" : "bottom-right",
  };

  if (!config.apiBase || !config.botId || !config.apiKey) {
    console.error("SupportBot widget needs data-api-base-url, data-bot-id, and data-api-key.");
    return;
  }

  const host = document.createElement("div");
  host.setAttribute("data-supportbot-widget", "");
  host.style.setProperty("--supportbot-color", config.color);
  host.style.setProperty(config.position === "bottom-left" ? "left" : "right", "22px");
  host.style.setProperty(config.position === "bottom-left" ? "right" : "left", "auto");
  const root = host.attachShadow({ mode: "open" });
  root.innerHTML = `
    <style>
      :host { all: initial; --brand: var(--supportbot-color); --ink: #20232a; --muted: #707784; --line: #e6e9ee; font-family: Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; color: var(--ink); }
      * { box-sizing: border-box; }
      .launcher-wrap { position: fixed; z-index: 2147483000; bottom: 22px; display: flex; align-items: flex-end; gap: 12px; }
      .launcher { display: grid; place-items: center; width: 60px; height: 60px; border: 0; border-radius: 50%; background: var(--brand); color: white; box-shadow: 0 8px 24px rgba(15,25,45,.24); cursor: pointer; transition: transform .18s, box-shadow .18s; }
      .launcher:hover { transform: translateY(-2px); box-shadow: 0 11px 28px rgba(15,25,45,.28); }
      .launcher svg { width: 27px; height: 27px; }
      .callout { display: grid; gap: 2px; max-width: 230px; margin-bottom: 4px; padding: 12px 16px; border: 1px solid rgba(25,35,50,.07); border-radius: 12px; background: white; box-shadow: 0 6px 24px rgba(15,25,45,.14); color: #4b515b; cursor: pointer; }
      .callout strong { color: #303640; font-size: 14px; font-weight: 650; }
      .callout span { color: var(--muted); font-size: 13px; }
      .panel { position: fixed; z-index: 2147482999; bottom: 94px; display: none; flex-direction: column; width: min(380px, calc(100vw - 32px)); height: min(570px, calc(100dvh - 122px)); overflow: hidden; border: 1px solid rgba(20,30,45,.12); border-radius: 18px; background: #fff; box-shadow: 0 18px 60px rgba(15,25,45,.22); }
      .panel.open { display: flex; animation: rise .2s ease-out; }
      .top { display: flex; align-items: center; gap: 12px; min-height: 78px; padding: 15px 18px; background: var(--brand); color: #fff; }
      .brand-icon { display: grid; place-items: center; width: 38px; height: 38px; flex: 0 0 38px; border: 1px solid rgba(255,255,255,.45); border-radius: 50%; background: rgba(255,255,255,.16); }
      .brand-icon svg { width: 21px; height: 21px; }
      .head-copy { display: grid; gap: 3px; min-width: 0; flex: 1; }
      .head-copy strong { overflow: hidden; font-size: 16px; font-weight: 650; text-overflow: ellipsis; white-space: nowrap; }
      .head-copy span { display: flex; align-items: center; gap: 6px; color: rgba(255,255,255,.88); font-size: 12px; }
      .online { width: 7px; height: 7px; border-radius: 50%; background: #8df0b4; }
      .close { display: grid; place-items: center; width: 34px; height: 34px; border: 0; border-radius: 50%; background: rgba(255,255,255,.14); color: white; cursor: pointer; }
      .close:hover { background: rgba(255,255,255,.24); }
      .messages { display: flex; flex: 1; flex-direction: column; gap: 12px; overflow-y: auto; padding: 18px 16px; background: #fafbfc; }
      .message { max-width: 88%; padding: 11px 13px; border-radius: 14px; font-size: 14px; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; }
      .message.bot { align-self: flex-start; border: 1px solid var(--line); border-bottom-left-radius: 5px; background: white; color: #333944; }
      .message.user { align-self: flex-end; border-bottom-right-radius: 5px; background: var(--brand); color: white; }
      .message.pending { color: var(--muted); font-style: italic; }
      .composer-wrap { padding: 12px; border-top: 1px solid var(--line); background: white; }
      .form { display: flex; align-items: flex-end; gap: 8px; padding: 7px 7px 7px 12px; border: 1px solid #dfe3e9; border-radius: 15px; background: white; }
      .form:focus-within { border-color: var(--brand); box-shadow: 0 0 0 3px color-mix(in srgb, var(--brand) 15%, transparent); }
      textarea { display: block; flex: 1; min-width: 0; max-height: 104px; resize: none; border: 0; outline: 0; background: transparent; color: var(--ink); font: inherit; font-size: 14px; line-height: 1.45; }
      textarea::placeholder { color: #929aa6; }
      .send { display: grid; place-items: center; width: 36px; height: 36px; flex: 0 0 36px; border: 0; border-radius: 11px; background: var(--brand); color: white; cursor: pointer; }
      .send:disabled { opacity: .42; cursor: not-allowed; }
      .send svg { width: 18px; height: 18px; }
      .footnote { margin: 9px 2px 0; color: #929aa6; font-size: 10px; text-align: center; }
      @keyframes rise { from { opacity: 0; transform: translateY(8px); } to { opacity: 1; transform: translateY(0); } }
      @media (max-width: 520px) {
        .launcher-wrap { right: 14px; bottom: 14px; }
        :host([data-position="bottom-left"]) .launcher-wrap { right: auto; left: 14px; }
        .callout { max-width: 190px; padding: 10px 12px; }
        .launcher { width: 56px; height: 56px; }
        .panel { right: 12px !important; bottom: 82px; width: calc(100vw - 24px); height: min(620px, calc(100dvh - 98px)); }
        :host([data-position="bottom-left"]) .panel { right: auto !important; left: 12px; }
      }
    </style>
    <div class="launcher-wrap">
      <button class="callout" type="button" aria-label="Open support chat"><strong>We're online!</strong><span></span></button>
      <button class="launcher" type="button" aria-label="Open support chat" aria-expanded="false">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 11.5a6.5 6.5 0 0 1-6.5 6.5H8l-4 3v-4.5A6.5 6.5 0 0 1 2 12V8.5A6.5 6.5 0 0 1 8.5 2h5A6.5 6.5 0 0 1 20 8.5z"/><path d="M8 9h7M8 12.5h5"/></svg>
      </button>
    </div>
    <section class="panel" role="dialog" aria-label="Support chat" aria-modal="false">
      <div class="top">
        <span class="brand-icon"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 11.5a6.5 6.5 0 0 1-6.5 6.5H8l-4 3v-4.5A6.5 6.5 0 0 1 2 12V8.5A6.5 6.5 0 0 1 8.5 2h5A6.5 6.5 0 0 1 20 8.5z"/></svg></span>
        <div class="head-copy"><strong></strong><span><i class="online"></i> We're here to help</span></div>
        <button class="close" type="button" aria-label="Close chat"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18"/></svg></button>
      </div>
      <div class="messages" aria-live="polite"></div>
      <div class="composer-wrap">
        <form class="form">
          <textarea rows="1" maxlength="1000" aria-label="Message" placeholder="Type your message..."></textarea>
          <button class="send" type="submit" aria-label="Send message" disabled><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14M13 6l6 6-6 6"/></svg></button>
        </form>
        <p class="footnote">Powered by SupportBot</p>
      </div>
    </section>`;

  host.dataset.position = config.position;
  const launcherWrap = root.querySelector(".launcher-wrap");
  const panel = root.querySelector(".panel");
  const launcher = root.querySelector(".launcher");
  const callout = root.querySelector(".callout");
  const close = root.querySelector(".close");
  const title = root.querySelector(".head-copy strong");
  const calloutLine = root.querySelector(".callout span");
  const messages = root.querySelector(".messages");
  const form = root.querySelector(".form");
  const textarea = root.querySelector("textarea");
  const send = root.querySelector(".send");
  launcherWrap.style.left = config.position === "bottom-left" ? "22px" : "auto";
  launcherWrap.style.right = config.position === "bottom-right" ? "22px" : "auto";
  panel.style.left = config.position === "bottom-left" ? "22px" : "auto";
  panel.style.right = config.position === "bottom-right" ? "22px" : "auto";
  title.textContent = config.title;
  calloutLine.textContent = config.title;
  textarea.placeholder = `Message ${config.title}...`;

  const sessionId = `widget-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
  let busy = false;
  let isOpen = false;

  function appendMessage(role, content, extraClass = "") {
    const node = document.createElement("div");
    node.className = `message ${role} ${extraClass}`.trim();
    node.textContent = content;
    messages.appendChild(node);
    messages.scrollTop = messages.scrollHeight;
    return node;
  }

  function setOpen(open) {
    isOpen = open;
    panel.classList.toggle("open", open);
    launcher.setAttribute("aria-expanded", String(open));
    launcher.setAttribute("aria-label", open ? "Close support chat" : "Open support chat");
    launcherWrap.querySelector(".callout").hidden = open;
    if (open && messages.childElementCount === 0) appendMessage("bot", config.greeting);
    if (open) textarea.focus();
  }

  launcher.addEventListener("click", () => setOpen(!isOpen));
  callout.addEventListener("click", () => setOpen(true));
  close.addEventListener("click", () => setOpen(false));
  textarea.addEventListener("input", () => { send.disabled = busy || !textarea.value.trim(); });
  textarea.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      form.requestSubmit();
    }
  });

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const message = textarea.value.trim();
    if (!message || busy) return;
    appendMessage("user", message);
    textarea.value = "";
    send.disabled = true;
    busy = true;
    const pending = appendMessage("bot", "Writing a reply...", "pending");
    try {
      const response = await fetch(`${config.apiBase}/v1/bots/${encodeURIComponent(config.botId)}/chat`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-API-Key": config.apiKey },
        body: JSON.stringify({ session_id: sessionId, message }),
      });
      const data = await response.json();
      if (!response.ok) {
        const code = data?.error?.code || data?.error;
        if (code === "origin_not_allowed") throw new Error("This website isn't allowed to use this chat key. Add its origin in your SupportBot API key settings.");
        throw new Error(data?.error?.message || "We couldn't send that message. Please try again.");
      }
      pending.classList.remove("pending");
      pending.textContent = data.reply || "I don't have a reply right now. Please try again.";
    } catch (error) {
      pending.classList.remove("pending");
      pending.textContent = error instanceof Error ? error.message : "Connection issue. Please try again.";
    } finally {
      busy = false;
      send.disabled = !textarea.value.trim();
      textarea.focus();
      messages.scrollTop = messages.scrollHeight;
    }
  });

  (document.body || document.documentElement).appendChild(host);
})();
