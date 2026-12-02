// f9s landing page behaviour. No dependencies.
//
// Two values are filled in after launch. While they are empty the team
// section shows an email link and no analytics script is loaded.
const FORMSPREE_ID = ""; // e.g. "xabcdwxy" from https://formspree.io/f/xabcdwxy
const CF_ANALYTICS_TOKEN = ""; // Cloudflare Web Analytics site token

// --- copy buttons ---------------------------------------------------------
for (const btn of document.querySelectorAll("[data-copy]")) {
  btn.addEventListener("click", async () => {
    const text = btn.dataset.copy;
    let ok = false;
    try {
      await navigator.clipboard.writeText(text);
      ok = true;
    } catch {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.setAttribute("readonly", "");
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.append(ta);
      ta.select();
      try { ok = document.execCommand("copy"); } catch { ok = false; }
      ta.remove();
    }
    btn.textContent = ok ? "Copied" : "Select and copy";
    setTimeout(() => { btn.textContent = "Copy"; }, 2000);
  });
}

// --- demo video -----------------------------------------------------------
// Plays on its own unless the visitor asked for less motion or less data.
const demo = document.getElementById("demo");
if (demo) {
  const lessMotion = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const saveData = navigator.connection && navigator.connection.saveData;
  if (!lessMotion && !saveData) {
    demo.play().catch(() => { /* autoplay refused: the controls remain */ });
  }
}

// --- team form ------------------------------------------------------------
const form = document.getElementById("team-form");
const fallback = document.getElementById("team-fallback");
const statusEl = document.getElementById("team-status");

function setStatus(state, message) {
  statusEl.dataset.state = state;
  statusEl.textContent = message;
}

if (form && FORMSPREE_ID) {
  const endpoint = `https://formspree.io/f/${FORMSPREE_ID}`;
  form.action = endpoint;
  form.hidden = false;
  fallback.hidden = true;

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const email = form.elements.email;
    if (!email.value.trim() || !email.checkValidity()) {
      setStatus("error", "Enter a work email so the maintainer can reply.");
      email.focus();
      return;
    }
    const send = form.querySelector(".send");
    send.disabled = true;
    send.textContent = "Sending";
    setStatus("", "");
    try {
      const res = await fetch(endpoint, {
        method: "POST",
        headers: { Accept: "application/json" },
        body: new FormData(form),
      });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        const reason = (data.errors || []).map((e) => e.message).join("; ") || `HTTP ${res.status}`;
        throw new Error(reason);
      }
      const address = email.value.trim();
      for (const el of form.querySelectorAll(".field, .trap")) el.hidden = true;
      setStatus("ok", `Sent. The maintainer will reply to ${address}.`);
      statusEl.focus();
    } catch (err) {
      setStatus("error", `Not sent (${err.message}). Use the email link above instead.`);
      fallback.hidden = false;
      send.disabled = false;
      send.textContent = "Send";
    }
  });
}

// --- single-key navigation, as in the terminal UI -------------------------
// On by default with a visible switch, so it can be turned off (WCAG 2.1.4).
const hints = document.querySelector(".hints");
const toggle = document.getElementById("keys-toggle");
const KEYS_PREF = "f9s-keys";

function readPref() {
  try { return localStorage.getItem(KEYS_PREF) !== "off"; } catch { return true; }
}
function writePref(on) {
  try { localStorage.setItem(KEYS_PREF, on ? "on" : "off"); } catch { /* storage blocked: session-only */ }
}

if (hints && toggle) {
  let keysOn = readPref();
  const render = () => {
    toggle.setAttribute("aria-pressed", String(keysOn));
    toggle.textContent = keysOn ? "keys on" : "keys off"; // name stays "Single-key shortcuts" via aria-label
    hints.classList.toggle("keys-off", !keysOn);
  };
  toggle.hidden = false;
  render();
  toggle.addEventListener("click", () => { keysOn = !keysOn; writePref(keysOn); render(); });

  // Must match the media query in styles.css that hides the hints and the toggle.
  const hintsHidden = matchMedia("(hover: none), (max-width: 40rem)");

  const targets = new Map();
  for (const link of hints.querySelectorAll("a[data-key]")) targets.set(link.dataset.key, link);

  document.addEventListener("keydown", (event) => {
    if (!keysOn || hintsHidden.matches || event.defaultPrevented || event.repeat) return;
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const t = event.target;
    if (t instanceof HTMLElement && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT|VIDEO)$/.test(t.tagName))) return;
    const link = targets.get(event.key);
    if (!link) return;
    event.preventDefault();
    const href = link.getAttribute("href");
    if (!href.startsWith("#")) { location.href = href; return; }
    const section = document.querySelector(href);
    if (!section) return;
    section.scrollIntoView({ block: "start" });
    section.focus({ preventScroll: true });
    history.replaceState(null, "", href);
  });
}

// --- analytics ------------------------------------------------------------
if (CF_ANALYTICS_TOKEN) {
  const s = document.createElement("script");
  s.defer = true;
  s.src = "https://static.cloudflareinsights.com/beacon.min.js";
  s.dataset.cfBeacon = JSON.stringify({ token: CF_ANALYTICS_TOKEN });
  document.head.append(s);
}
