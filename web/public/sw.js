// SLOP-DUEL Service Worker
// Intentionally minimal and auth-safe:
// - Caches ONLY static PWA manifest & icon assets.
// - Never intercepts HTML, JS, CSS, /api/*, /unlock, or WebSocket requests so
//   deployments are always fresh and passcode/cookie redirects never conflict.

const CACHE_NAME = 'slop-duel-pwa-assets-v1';
const STATIC_PWA_ASSETS = new Set([
  '/manifest.json',
  '/icon.svg',
  '/icon-192.png',
  '/icon-512.png',
  '/icon-maskable-512.png',
  '/apple-touch-icon.png',
]);

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) => cache.addAll(Array.from(STATIC_PWA_ASSETS)))
      .catch(() => {
        // Ignore precache errors (e.g. gated behind /unlock before login)
      })
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((key) => key !== CACHE_NAME)
            .map((key) => caches.delete(key)),
        ),
      )
      .then(() => self.clients.claim()),
  );
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  // Pass everything except our static PWA manifest/icons directly to the browser network stack.
  if (!STATIC_PWA_ASSETS.has(url.pathname)) return;

  event.respondWith(
    caches.open(CACHE_NAME).then(async (cache) => {
      try {
        const networkResponse = await fetch(request);
        if (networkResponse && networkResponse.ok && networkResponse.type === 'basic') {
          cache.put(request, networkResponse.clone()).catch(() => {});
        }
        return networkResponse;
      } catch {
        const cached = await cache.match(request);
        if (cached) return cached;
        throw new Error('Offline and asset not cached');
      }
    }),
  );
});
