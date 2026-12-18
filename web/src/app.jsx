import { useEffect, useRef, useState } from "preact/hooks"
import { api } from "./api.js"
import { applyTheme, loadLocale, t, watchTheme } from "./i18n.js"
import { BoardPage } from "./board.jsx"
import { BoardList, Login, People, Profile, Settings, Setup } from "./pages.jsx"
import { Spinner, Toaster, useDismiss } from "./ui.jsx"

function normalize(path) {
  if (path.length > 1 && path.endsWith("/")) return path.replace(/\/+$/, "")
  return path || "/"
}

function destination(path) {
  const next = normalize(path)
  if (next === "/login" || next === "/setup") return "/"
  return next
}

export function App() {
  const [user, setUser] = useState(null)
  const [ready, setReady] = useState(false)
  const [setupNeeded, setSetupNeeded] = useState(false)
  const [route, setRoute] = useState(normalize(location.pathname))
  const [locale, setLocale] = useState("en")

  function go(path) {
    const next = normalize(path)
    if (location.pathname !== next) history.pushState({}, "", next)
    setRoute(next)
  }

  useEffect(() => {
    const clean = normalize(location.pathname)
    if (location.pathname !== clean) history.replaceState({}, "", clean)
    const onPop = () => setRoute(normalize(location.pathname))
    window.addEventListener("popstate", onPop)
    return () => window.removeEventListener("popstate", onPop)
  }, [])

  useEffect(() => {
    const onGone = () => setUser(null)
    window.addEventListener("nook:unauthorized", onGone)
    return () => window.removeEventListener("nook:unauthorized", onGone)
  }, [])

  useEffect(() => {
    let stop = false
    ;(async () => {
      const me = await api("/api/v1/me", { quiet: true })
      if (me.status === 200) {
        await loadLocale(me.data.locale || "en")
        applyTheme(me.data.theme || "auto")
        if (!stop) {
          setUser(me.data)
          setLocale(me.data.locale || "en")
        }
      } else {
        await loadLocale("en")
        const setup = await api("/api/v1/setup", { quiet: true })
        if (!stop) setSetupNeeded(!!setup.data?.needed)
      }
      if (!stop) setReady(true)
    })()
    return () => { stop = true }
  }, [])

  useEffect(() => watchTheme(() => user?.theme || "auto"), [user])

  async function refreshUser(next) {
    if (next) {
      await loadLocale(next.locale || "en")
      applyTheme(next.theme || "auto")
      setLocale(next.locale || "en")
      setUser(next)
      return
    }
    const me = await api("/api/v1/me")
    if (me.status === 200) await refreshUser(me.data)
  }

  if (!ready) return <><main><Spinner /></main><Toaster /></>

  if (!user) {
    const next = destination(route)
    if (setupNeeded) {
      return <Setup onDone={async (created) => { setSetupNeeded(false); await refreshUser(created); go(next) }} />
    }
    return <Login onDone={async (created) => { await refreshUser(created); go(next) }} />
  }

  const boardMatch = route.match(/^\/boards\/(\d+)$/)
  let page
  if (route === "/settings") page = <Settings user={user} onUser={refreshUser} locale={locale} />
  else if (route === "/profile") page = <Profile user={user} onUser={refreshUser} locale={locale} />
  else if (route === "/people" && user.is_admin) page = <People locale={locale} />
  else if (boardMatch) page = <BoardPage id={boardMatch[1]} user={user} locale={locale} go={go} />
  else page = <BoardList locale={locale} go={go} />

  return (
    <>
      <Shell user={user} route={route} go={go} onLogout={async () => {
        const res = await api("/api/v1/auth/logout", { method: "POST", body: {} })
        if (res.status !== 204) return false
        setUser(null)
        go("/login")
        return true
      }} />
      {page}
      <Toaster />
    </>
  )
}

function Shell({ user, route, go, onLogout }) {
  const [open, setOpen] = useState(false)
  const [leaving, setLeaving] = useState(false)
  const menuRef = useRef(null)
  useDismiss(open, menuRef, () => setOpen(false))
  const onBoard = /^\/boards\/\d+$/.test(route)
  return (
    <header class="top">
      <button type="button" class="mark" onClick={() => go("/")}>nook</button>
      {onBoard ? <button type="button" class="ghost" onClick={() => go("/")}>{t("board.back")}</button> : <span class="board-name">{titleFor(route)}</span>}
      <span class="spacer" />
      <div class="menu-wrap" ref={menuRef}>
        <button type="button" class="av" style={{ background: "#3c4f8a" }} aria-expanded={open} aria-label={t("nav.menu")} onClick={() => setOpen((v) => !v)}>
          {(user.display_name || user.username || "?").trim().slice(0, 1).toUpperCase()}
        </button>
        {open && (
          <div class="menu" role="menu">
            <button type="button" onClick={() => { setOpen(false); go("/profile") }}>{t("nav.profile")}</button>
            <button type="button" onClick={() => { setOpen(false); go("/settings") }}>{t("nav.settings")}</button>
            {user.is_admin && <button type="button" onClick={() => { setOpen(false); go("/people") }}>{t("nav.people")}</button>}
            <button type="button" disabled={leaving} onClick={async () => {
              if (leaving) return
              setLeaving(true)
              const ok = await onLogout()
              if (!ok) setLeaving(false)
              setOpen(false)
            }}>{t("logout")}</button>
          </div>
        )}
      </div>
    </header>
  )
}

function titleFor(route) {
  if (route === "/settings") return t("settings.title")
  if (route === "/profile") return t("profile.title")
  if (route === "/people") return t("users.title")
  return t("boards.title")
}
