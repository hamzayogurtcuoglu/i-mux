// i-mux's service worker (D117): shows the notifications the computer
// pushes (encrypted for this browser alone) and opens the agent on a tap.
// It caches nothing: the app always comes from the computer, or from GitHub
// Pages (D136), where each computer has one of these, with its page in u.
const U = new URL(self.location.href).searchParams.get("u") || "";
const ICON = new URL("icon.svg", U || self.location.href).href;

self.addEventListener("push", (e) => {
  let d = {};
  try { d = e.data ? e.data.json() : {}; } catch {}
  e.waitUntil(self.registration.showNotification(d.title || "i-mux", {
    body: d.body || "",
    tag: d.tag || "imux",
    renotify: true,
    icon: ICON,
    badge: ICON,
    data: { pane: d.pane || "", prompt: d.prompt || "", answered: d.answered || {} },
    actions: Array.isArray(d.actions) ? d.actions.slice(0, 2) : [],
  }));
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const data = e.notification.data || {};
  const pane = data.pane || "";
  if ((e.action === "yes" || e.action === "no") && pane && data.prompt) {
    // Allow or Deny, sent from here (D137); when it cannot be, the agent
    // opens as a tap does.
    e.waitUntil(answer(pane, e.action === "yes", data).then((ok) => (ok ? null : open(pane))));
    return;
  }
  e.waitUntil(open(pane));
});

function open(pane) {
  const page = U || self.registration.scope;
  const url = page + (pane ? (U ? "&a=" : "#a=") + encodeURIComponent(pane) : "");
  return (async () => {
    const all = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    for (const c of all) {
      if (c.url.startsWith(page)) {
        c.postMessage({ open: pane });
        return c.focus();
      }
    }
    return self.clients.openWindow(url);
  })();
}

// The page's IndexedDB: the device key (a CryptoKey no code can read out)
// and, under this worker's scope, the device's id and its API (D137).
function stored(name) {
  return new Promise((ok, fail) => {
    const req = indexedDB.open("imux-phone", 1);
    req.onupgradeneeded = () => req.result.createObjectStore("keys");
    req.onerror = () => fail(req.error);
    req.onsuccess = () => {
      const db = req.result;
      const get = db.transaction("keys", "readonly").objectStore("keys").get(name);
      get.onsuccess = () => { db.close(); ok(get.result); };
      get.onerror = () => { db.close(); fail(get.error); };
    };
  });
}

function b64u(bytes) {
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

// answer seals `answer` with the device key, as the page seals its
// messages, and sends it: true when the computer took it.
async function answer(pane, yes, data) {
  try {
    const ctx = await stored("ctx:" + self.registration.scope);
    if (!ctx || !ctx.id || !ctx.api || !ctx.key) return false;
    const key = await stored(ctx.key);
    if (!(key instanceof CryptoKey)) return false;
    const enc = new TextEncoder();
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const plain = enc.encode(JSON.stringify({ op: "answer", pane, yes, prompt: data.prompt, ts: Date.now() }));
    const ct = new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: enc.encode(ctx.id) }, key, plain));
    const sealed = new Uint8Array(12 + ct.length);
    sealed.set(iv);
    sealed.set(ct, 12);
    const r = await fetch(ctx.api + "api/cmd", { method: "POST", body: JSON.stringify({ d: ctx.id, m: b64u(sealed) }) });
    if (r.status !== 204) return false;
  } catch {
    return false;
  }
  // Answered: what it became, said briefly; not saying it changes nothing.
  try {
    const said = (data.answered || {})[yes ? "yes" : "no"];
    if (said) await self.registration.showNotification(said, { tag: "answered-" + pane, icon: ICON, badge: ICON, silent: true });
  } catch {}
  return true;
}
