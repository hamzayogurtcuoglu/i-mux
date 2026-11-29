// i-mux's service worker (D117): shows the notifications the computer
// pushes (encrypted for this browser alone) and opens the agent on a tap.
// It caches nothing: the app always comes from the computer.
self.addEventListener("push", (e) => {
  let d = {};
  try { d = e.data ? e.data.json() : {}; } catch {}
  e.waitUntil(self.registration.showNotification(d.title || "i-mux", {
    body: d.body || "",
    tag: d.tag || "imux",
    renotify: true,
    icon: "icon.svg",
    badge: "icon.svg",
    data: { pane: d.pane || "" },
  }));
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const pane = (e.notification.data && e.notification.data.pane) || "";
  const url = self.registration.scope + (pane ? "#a=" + encodeURIComponent(pane) : "");
  e.waitUntil((async () => {
    const all = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    for (const c of all) {
      if (c.url.startsWith(self.registration.scope)) {
        c.postMessage({ open: pane });
        return c.focus();
      }
    }
    return self.clients.openWindow(url);
  })());
});
