import { useEffect, useRef, useState } from "preact/hooks"
import { t } from "./i18n.js"

export function Spinner() {
  return <div class="spinner" role="status" aria-label={t("common.loading")} />
}

// A local response can finish in one frame, before the spinner is painted.
// Hold the loading state long enough that the spinner is actually seen.
export function holdUntil(started, ms = 400) {
  const left = ms - (Date.now() - started)
  if (left <= 0) return Promise.resolve()
  return new Promise((resolve) => setTimeout(resolve, left))
}

export function notify(text) {
  window.dispatchEvent(new CustomEvent("nook:toast", { detail: { text } }))
}

function textFor(detail) {
  const code = detail?.error || ""
  const status = detail?.status
  const path = detail?.path || ""
  if (status === 401 && path === "/api/v1/auth/login") return t("login.failed")
  if (status === 401) return t("error.unauthorized")
  if (status === 429 || code === "rate_limited") return t("login.rate")
  if (code === "disabled") return t("login.disabled")
  if (code === "forbidden") return t("error.forbidden")
  if (code === "conflict" || code === "target_required") return t("error.conflict")
  if (code === "last_admin") return t("users.lastAdmin")
  if (code === "first_admin") return t("users.firstAdmin")
  if (code === "last_owner") return t("users.lastOwner")
  if (code === "last_column") return t("column.last")
  if (code === "setup_closed") return t("setup.closed")
  if (detail?.field === "current_password") return t("profile.passwordWrong")
  if (code === "validation") return t("error.validation")
  return t("error.generic")
}

export function Toaster() {
  const [items, setItems] = useState([])
  const seq = useRef(0)
  useEffect(() => {
    function push(text, kind) {
      if (!text) return
      const item = { id: ++seq.current, text, kind }
      setItems((list) => [...list, item].slice(-4))
      setTimeout(() => {
        setItems((list) => list.filter((entry) => entry.id !== item.id))
      }, 4200)
    }
    function onErr(e) { push(textFor(e.detail), "error") }
    function onOk(e) { push(e.detail?.text, "ok") }
    window.addEventListener("nook:error", onErr)
    window.addEventListener("nook:toast", onOk)
    return () => {
      window.removeEventListener("nook:error", onErr)
      window.removeEventListener("nook:toast", onOk)
    }
  }, [])
  if (!items.length) return null
  return (
    <div class="toasts">
      {items.map((item) => (
        <div class={"toast " + item.kind} key={item.id} role={item.kind === "error" ? "alert" : "status"}>{item.text}</div>
      ))}
    </div>
  )
}

export function useDismiss(open, ref, onClose) {
  useEffect(() => {
    if (!open) return
    function down(event) {
      if (ref.current && ref.current.contains(event.target)) return
      onClose()
    }
    document.addEventListener("pointerdown", down)
    return () => document.removeEventListener("pointerdown", down)
  }, [open, ref, onClose])
}
