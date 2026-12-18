export function csrfToken() {
  const match = document.cookie.match(/(?:^|; )nook_csrf=([^;]*)/)
  return match ? decodeURIComponent(match[1]) : ""
}

export async function api(path, options = {}) {
  const method = options.method || "GET"
  const headers = { Accept: "application/json" }
  let body
  if (options.body !== undefined) {
    headers["Content-Type"] = "application/json"
    body = JSON.stringify(options.body)
  }
  if (method !== "GET" && method !== "HEAD") {
    headers["X-CSRF-Token"] = csrfToken()
  }
  const res = await fetch(path, { method, headers, body, credentials: "same-origin" })
  if (res.status === 401 && path !== "/api/v1/me" && path !== "/api/v1/auth/login" && !path.startsWith("/api/v1/setup")) {
    window.dispatchEvent(new Event("nook:unauthorized"))
  }
  if (res.status === 204) {
    const result = { status: res.status, data: null }
    report(path, options, result)
    return result
  }
  const text = await res.text()
  let data = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = { error: "internal" }
    }
  }
  const result = { status: res.status, data }
  report(path, options, result)
  return result
}

function report(path, options, result) {
  if (options.quiet || result.status < 400) return
  window.dispatchEvent(new CustomEvent("nook:error", {
    detail: { status: result.status, error: result.data?.error || "", field: result.data?.field || "", path },
  }))
}
