const CACHE = "nook-shell-v1"

self.addEventListener("install", function (event) {
  event.waitUntil(self.skipWaiting())
})

self.addEventListener("activate", function (event) {
  event.waitUntil(self.clients.claim())
})

self.addEventListener("fetch", function (event) {
  var request = event.request
  if (request.method !== "GET") return
  var url = new URL(request.url)
  if (url.origin !== self.location.origin) return
  if (url.pathname.indexOf("/api/") === 0) return
  event.respondWith(
    fetch(request).then(function (response) {
      if (response && response.ok && response.type === "basic") {
        var copy = response.clone()
        caches.open(CACHE).then(function (cache) { cache.put(request, copy) })
      }
      return response
    }).catch(function () {
      return caches.match(request)
    })
  )
})
