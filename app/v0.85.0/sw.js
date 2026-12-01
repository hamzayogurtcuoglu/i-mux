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
    data: { pane: d.pane || "" },
  }));
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const pane = (e.notification.data && e.notification.data.pane) || "";
  const page = U || self.registration.scope;
  const url = page + (pane ? (U ? "&a=" : "#a=") + encodeURIComponent(pane) : "");
  e.waitUntil((async () => {
    const all = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    for (const c of all) {
      if (c.url.startsWith(page)) {
        c.postMessage({ open: pane });
        return c.focus();
      }
    }
    return self.clients.openWindow(url);
  })());
});
