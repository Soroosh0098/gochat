// Cache only public application shell resources; authenticated APIs and uploads stay network-only.
// The static-export build substitutes a versioned cache and exact generated assets.
const CACHE = "gochat-shell-dev";
const PRECACHE = /* PRECACHE */ [];
self.addEventListener("install", (e) =>
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(PRECACHE))),
);
self.addEventListener("activate", (e) =>
  e.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((k) => k.startsWith("gochat-shell-") && k !== CACHE)
            .map((k) => caches.delete(k)),
        ),
      )
      .then(() => self.clients.claim()),
  ),
);
// Waiting updates become active only when a client explicitly requests it.
self.addEventListener("message", (e) => {
  if (e.data?.type === "GOCHAT_ACTIVATE") e.waitUntil(self.skipWaiting());
});
self.addEventListener("fetch", (e) => {
  const u = new URL(e.request.url);
  if (
    e.request.method !== "GET" ||
    u.origin !== self.location.origin ||
    u.pathname.startsWith("/api/") ||
    u.pathname.startsWith("/uploads/") ||
    u.pathname === "/ws" ||
    u.pathname === "/healthz"
  )
    return;
  if (e.request.mode === "navigate") {
    e.respondWith(fetch(e.request).catch(() => caches.match("/")));
    return;
  }
  if (PRECACHE.includes(u.pathname)) {
    e.respondWith(
      caches.match(e.request).then(
        (hit) =>
          hit ||
          fetch(e.request).then((r) => {
            if (r.ok) {
              const copy = r.clone();
              caches.open(CACHE).then((c) => c.put(e.request, copy));
            }
            return r;
          }),
      ),
    );
  }
});
self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  e.waitUntil(
    self.clients
      .matchAll({ type: "window", includeUncontrolled: true })
      .then((clients) => {
        const same = clients.find(
          (c) => new URL(c.url).origin === self.location.origin,
        );
        return same ? same.focus() : self.clients.openWindow("/");
      }),
  );
});
