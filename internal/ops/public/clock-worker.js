// Keeps a clock's page and what it is made of, so it opens without a network.
// What the page keeps by itself, presses and names, is not in here. It is
// served under /clock/ and sees nothing outside of it but the page's own files.
const KEEP = "clock-1";
addEventListener("install", () => skipWaiting());
addEventListener("activate", (e) => e.waitUntil(clients.claim()));
addEventListener("fetch", (e) => {
  const { request } = e;
  if (request.method !== "GET" || new URL(request.url).origin !== location.origin) return;
  if (new URL(request.url).pathname === "/healthz") return; // it asks whether there is a network: a kept yes would be a lie
  const fresh = () =>
    fetch(request).then((res) => {
      // A closed clock answers 404: then the kept page goes too.
      if (res.ok || res.status === 404) {
        const copy = res.clone();
        e.waitUntil(caches.open(KEEP).then((c) => (res.ok ? c.put(request, copy) : c.delete(request))));
      }
      return res;
    });
  // Files named after what is in them never change; the page itself does.
  if (new URL(request.url).pathname.startsWith("/assets/")) e.respondWith(caches.match(request).then((hit) => hit ?? fresh()));
  else e.respondWith(fresh().catch(async () => (await caches.match(request)) ?? Response.error()));
});
