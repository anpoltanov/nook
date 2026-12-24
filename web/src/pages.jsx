import { useEffect, useRef, useState } from "preact/hooks"
import { api } from "./api.js"
import { applyTheme, t } from "./i18n.js"
import { holdUntil, notify, Spinner } from "./ui.jsx"

const ZONES = ["UTC", "Europe/Moscow", "Europe/Kaliningrad", "Europe/Samara", "Asia/Yekaterinburg", "Asia/Omsk", "Asia/Krasnoyarsk", "Asia/Irkutsk", "Asia/Yakutsk", "Asia/Vladivostok", "Europe/Berlin", "Europe/Helsinki", "America/New_York"]

export function Login({ onDone }) {
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState("")
  const [busy, setBusy] = useState(false)
  async function submit(e) {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    setError("")
    const res = await api("/api/v1/auth/login", { method: "POST", body: { username, password } })
    setBusy(false)
    if (res.status === 200) { onDone(res.data); return }
    if (res.status === 403) setError(t("login.disabled"))
    else if (res.status === 429) setError(t("login.rate"))
    else setError(t("login.failed"))
  }
  return (
    <div class="auth">
      <form class="panel" onSubmit={submit}>
        <h1>{t("login.title")}</h1>
        <label class="field"><span>{t("login.username")}</span><input value={username} autocomplete="username" onInput={(e) => setUsername(e.currentTarget.value)} /></label>
        <label class="field"><span>{t("login.password")}</span><input type="password" value={password} autocomplete="current-password" onInput={(e) => setPassword(e.currentTarget.value)} /></label>
        {error && <p class="error">{error}</p>}
        <button class="primary" type="submit" disabled={busy}>{t("login.submit")}</button>
      </form>
    </div>
  )
}

export function Setup({ onDone }) {
  const [username, setUsername] = useState("")
  const [display, setDisplay] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState("")
  const [busy, setBusy] = useState(false)
  async function submit(e) {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    const res = await api("/api/v1/setup", { method: "POST", body: { username, password, display_name: display } })
    setBusy(false)
    if (res.status === 201) { onDone(res.data); return }
    if (res.data?.field) setError(t("error.validation"))
    else if (res.status === 409) setError(t("setup.closed"))
    else setError(t("error.generic"))
  }
  return (
    <div class="auth">
      <form class="panel" onSubmit={submit}>
        <h1>{t("setup.title")}</h1>
        <p class="lede">{t("setup.lead")}</p>
        <label class="field"><span>{t("login.username")}</span><input value={username} autocomplete="username" onInput={(e) => setUsername(e.currentTarget.value)} /></label>
        <label class="field"><span>{t("setup.displayName")}</span><input value={display} onInput={(e) => setDisplay(e.currentTarget.value)} /></label>
        <label class="field"><span>{t("login.password")}</span><input type="password" value={password} autocomplete="new-password" onInput={(e) => setPassword(e.currentTarget.value)} /></label>
        {error && <p class="error">{error}</p>}
        <button class="primary" type="submit" disabled={busy}>{t("setup.submit")}</button>
      </form>
    </div>
  )
}

export function BoardList({ go, locale }) {
  const [boards, setBoards] = useState([])
  const [ready, setReady] = useState(false)
  const [title, setTitle] = useState("")
  const [error, setError] = useState("")
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [showArchived, setShowArchived] = useState(false)
  const nameField = useRef(null)
  const createGen = useRef(0)
  function closeCreate() {
    createGen.current += 1
    setOpen(false)
  }
  useEffect(() => {
    if (!open) return
    nameField.current?.focus()
    function onKey(e) { if (e.key === "Escape") closeCreate() }
    document.addEventListener("keydown", onKey)
    return () => document.removeEventListener("keydown", onKey)
  }, [open])
  function load() {
    api("/api/v1/boards").then((res) => {
      if (res.status === 200) setBoards(res.data.boards || [])
      setReady(true)
    })
  }
  useEffect(() => {
    let stop = false
    const started = Date.now()
    api("/api/v1/boards").then(async (res) => {
      if (res.status === 200) setBoards(res.data.boards || [])
      await holdUntil(started)
      if (!stop) setReady(true)
    })
    return () => { stop = true }
  }, [locale])
  if (!ready) return <main class="page"><Spinner /></main>
  async function create(e) {
    e.preventDefault()
    if (busy) return
    const gen = createGen.current
    setBusy(true)
    const res = await api("/api/v1/boards", { method: "POST", body: { title } })
    setBusy(false)
    if (gen !== createGen.current) {
      if (res.status === 201) load()
      return
    }
    if (res.status === 201) go("/boards/" + res.data.id)
    else setError(res.data?.field ? t("error.validation") : t("error.generic"))
  }
  const visible = boards.filter((board) => showArchived ? board.archived : !board.archived)
  const archivedCount = boards.filter((board) => board.archived).length
  return (
    <main class="page">
      <div class="row-actions">
        <h1>{t("boards.title")}</h1>
        <button type="button" class="primary" onClick={() => { setError(""); setTitle(""); setOpen(true) }}>{t("boards.create")}</button>
      </div>
      {visible.length === 0 && <p class="lede">{t("boards.empty")}</p>}
      <div class="board-list">
        {visible.map((board) => (
          <button type="button" class="board-link" key={board.id} onClick={() => go("/boards/" + board.id)}>
            <b>{board.title}</b><span class="note">{board.archived ? t("card.archived") : board.role}</span>
          </button>
        ))}
      </div>
      {archivedCount > 0 && (
        <button type="button" class="ghost sec" onClick={() => setShowArchived((v) => !v)}>
          {showArchived ? t("boards.hideArchived") : t("boards.showArchived")}
        </button>
      )}
      {open && (
        <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) closeCreate() }}>
          <form class="panel" role="dialog" aria-modal="true" onSubmit={create}>
            <h2>{t("boards.create")}</h2>
            <label class="field"><span>{t("boards.name")}</span><input ref={nameField} value={title} autoFocus onInput={(e) => setTitle(e.currentTarget.value)} /></label>
            {error && <p class="error">{error}</p>}
            <div class="dialog-actions">
              <button type="button" class="ghost" onClick={closeCreate}>{t("common.cancel")}</button>
              <button class="primary" type="submit" disabled={busy}>{t("boards.create")}</button>
            </div>
          </form>
        </div>
      )}
    </main>
  )
}

export function Settings({ user, onUser, locale }) {
  const zones = ZONES.includes(user.timezone) ? ZONES : [user.timezone, ...ZONES]
  const [busy, setBusy] = useState(false)
  async function save(patch) {
    if (busy) return
    setBusy(true)
    const res = await api("/api/v1/me", { method: "PATCH", body: patch })
    setBusy(false)
    if (res.status === 200) await onUser(res.data)
  }
  return (
    <main class="page">
      <h1>{t("settings.title")}</h1>
      <section class="sec">
        <h2>{t("settings.theme")}</h2>
        <div class="seg" role="group">
          {["light", "dark", "auto"].map((id) => (
            <button type="button" key={id} disabled={busy} aria-pressed={user.theme === id} onClick={() => { applyTheme(id); save({ theme: id }) }}>{t("settings.theme." + id)}</button>
          ))}
        </div>
      </section>
      <section class="sec">
        <h2>{t("settings.language")}</h2>
        <div class="seg" role="group">
          <button type="button" disabled={busy} aria-pressed={locale === "en"} onClick={() => save({ locale: "en" })}>English</button>
          <button type="button" disabled={busy} aria-pressed={locale === "ru"} onClick={() => save({ locale: "ru" })}>Русский</button>
        </div>
      </section>
      <label class="field sec"><span>{t("settings.timezone")}</span>
        <select value={user.timezone} disabled={busy} onChange={(e) => save({ timezone: e.currentTarget.value })}>
          {zones.map((zone) => <option key={zone} value={zone}>{zone}</option>)}
        </select>
      </label>
    </main>
  )
}

export function Profile({ user, onUser, locale }) {
  const [name, setName] = useState(user.display_name)
  const [email, setEmail] = useState(user.email || "")
  const [current, setCurrent] = useState("")
  const [next, setNext] = useState("")
  const [again, setAgain] = useState("")
  const [message, setMessage] = useState("")
  const [error, setError] = useState("")
  const [tokens, setTokens] = useState([])
  const [tokenName, setTokenName] = useState("")
  const [fresh, setFresh] = useState("")
  const [busy, setBusy] = useState("")
  const [tokensReady, setTokensReady] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  const [tokenOpen, setTokenOpen] = useState(false)
  useEffect(() => {
    let stop = false
    setTokensReady(false)
    const started = Date.now()
    api("/api/v1/me/tokens").then(async (res) => {
      if (stop) return
      if (res.status === 200) setTokens(res.data.tokens || [])
      await holdUntil(started)
      if (!stop) setTokensReady(true)
    })
    return () => { stop = true }
  }, [locale])
  async function saveProfile(e) {
    e.preventDefault()
    if (busy) return
    setBusy("profile")
    setError("")
    const res = await api("/api/v1/me", { method: "PATCH", body: { display_name: name, email } })
    setBusy("")
    if (res.status === 200) { await onUser(res.data); setMessage(t("settings.saved")); notify(t("settings.saved")) }
    else setError(t("error.validation"))
  }
  async function savePassword(e) {
    e.preventDefault()
    if (busy) return
    setError("")
    setMessage("")
    if (next !== again) { setError(t("profile.passwordMismatch")); notify(t("profile.passwordMismatch")); return }
    setBusy("password")
    const res = await api("/api/v1/me/password", { method: "POST", body: { current_password: current, new_password: next } })
    setBusy("")
    if (res.status === 204) { setMessage(t("profile.passwordChanged")); notify(t("profile.passwordChanged")); setCurrent(""); setNext(""); setAgain(""); setPasswordOpen(false) }
    else if (res.data?.field === "current_password") setError(t("profile.passwordWrong"))
    else setError(t("error.validation"))
  }
  async function createToken(e) {
    e.preventDefault()
    if (busy) return
    setBusy("token")
    const res = await api("/api/v1/me/tokens", { method: "POST", body: { name: tokenName } })
    setBusy("")
    if (res.status === 201) {
      setFresh(res.data.token)
      setTokenName("")
      setTokenOpen(false)
      setTokens((list) => [...list, { ...res.data, token: undefined }])
    } else setError(t("error.validation"))
  }
  async function revoke(id) {
    if (busy) return
    setBusy("revoke-" + id)
    const res = await api("/api/v1/me/tokens/" + id, { method: "DELETE" })
    setBusy("")
    if (res.status === 204) setTokens((list) => list.filter((item) => item.id !== id))
  }
  return (
    <main class="page">
      <h1>{t("profile.title")}</h1>
      <form onSubmit={saveProfile}>
        <div class="grid2">
          <label class="field"><span>{t("profile.displayName")}</span><input value={name} onInput={(e) => setName(e.currentTarget.value)} /></label>
          <label class="field"><span>{t("profile.email")}</span><input type="email" value={email} onInput={(e) => setEmail(e.currentTarget.value)} /></label>
        </div>
        <button class="primary" type="submit" disabled={busy === "profile"}>{t("common.save")}</button>
      </form>
      {passwordOpen ? (
        <form class="sec" onSubmit={savePassword}>
          <h2>{t("profile.changePassword")}</h2>
          <div class="grid2">
            <label class="field"><span>{t("profile.currentPassword")}</span><input type="password" autocomplete="current-password" value={current} onInput={(e) => setCurrent(e.currentTarget.value)} /></label>
            <label class="field"><span>{t("profile.newPassword")}</span><input type="password" autocomplete="new-password" value={next} onInput={(e) => setNext(e.currentTarget.value)} /></label>
          </div>
          <label class="field"><span>{t("profile.again")}</span><input type="password" autocomplete="new-password" value={again} onInput={(e) => setAgain(e.currentTarget.value)} /></label>
          <div class="dialog-actions">
            <button type="button" class="ghost" onClick={() => { setPasswordOpen(false); setCurrent(""); setNext(""); setAgain("") }}>{t("common.cancel")}</button>
            <button class="ghost" type="submit" disabled={busy === "password"}>{t("common.save")}</button>
          </div>
        </form>
      ) : (
        <p class="sec"><button type="button" class="ghost" onClick={() => setPasswordOpen(true)}>{t("profile.changePassword")}</button></p>
      )}
      {message && <p class="note">{message}</p>}
      {error && <p class="error">{error}</p>}
      <section class="sec">
        <h2>{t("profile.tokens")}</h2>
        <p class="note">{t("profile.lead")}</p>
        {!tokensReady && <Spinner />}
        {tokensReady && (
          <>
            {tokens.length === 0 && <p class="note">{t("profile.tokenEmpty")}</p>}
            {tokens.map((token) => (
              <div class="cardish row-actions" key={token.id}>
                <div><b>{token.name}</b><br /><small>{token.prefix}…</small></div>
                <button type="button" class="ghost" disabled={busy === "revoke-" + token.id} onClick={() => revoke(token.id)}>{t("profile.tokenRevoke")}</button>
              </div>
            ))}
            {fresh && <p class="token-once">{t("profile.tokenOnce")}<br />{fresh}</p>}
            {tokenOpen ? (
              <form onSubmit={createToken}>
                <label class="field"><span>{t("profile.tokenName")}</span><input value={tokenName} autoFocus onInput={(e) => setTokenName(e.currentTarget.value)} /></label>
                <div class="dialog-actions">
                  <button type="button" class="ghost" onClick={() => { setTokenOpen(false); setTokenName("") }}>{t("common.cancel")}</button>
                  <button class="ghost" type="submit" disabled={busy === "token"}>{t("profile.tokenCreate")}</button>
                </div>
              </form>
            ) : (
              <button type="button" class="ghost" onClick={() => setTokenOpen(true)}>{t("profile.tokenCreate")}</button>
            )}
          </>
        )}
      </section>
    </main>
  )
}

export function People({ locale }) {
  const [users, setUsers] = useState([])
  const [ready, setReady] = useState(false)
  const [open, setOpen] = useState(false)
  const [form, setForm] = useState({ username: "", display_name: "", password: "", is_admin: false })
  const [message, setMessage] = useState("")
  const [error, setError] = useState("")
  const [busy, setBusy] = useState("")
  const loginField = useRef(null)
  const createGen = useRef(0)
  function closeCreate() {
    createGen.current += 1
    setOpen(false)
  }
  useEffect(() => {
    if (!open) return
    loginField.current?.focus()
    function onKey(e) { if (e.key === "Escape") closeCreate() }
    document.addEventListener("keydown", onKey)
    return () => document.removeEventListener("keydown", onKey)
  }, [open])
  function load() {
    api("/api/v1/users").then((res) => {
      if (res.status === 200) setUsers(res.data.users || [])
      setReady(true)
    })
  }
  useEffect(() => {
    let stop = false
    const started = Date.now()
    api("/api/v1/users").then(async (res) => {
      if (res.status === 200) setUsers(res.data.users || [])
      await holdUntil(started)
      if (!stop) setReady(true)
    })
    return () => { stop = true }
  }, [locale])
  if (!ready) return <main class="page"><Spinner /></main>
  const founding = users.reduce((min, person) => Math.min(min, person.id), users[0]?.id ?? 0)
  async function create(e) {
    e.preventDefault()
    if (busy) return
    const gen = createGen.current
    setBusy("create")
    setError("")
    const res = await api("/api/v1/users", { method: "POST", body: form })
    setBusy("")
    if (res.status === 201) {
      notify(t("users.created"))
      load()
      if (gen !== createGen.current) return
      setMessage(t("users.created"))
      setForm({ username: "", display_name: "", password: "", is_admin: false })
      setOpen(false)
      return
    }
    if (gen === createGen.current) setError(t("error.validation"))
  }
  async function patch(person, key, body) {
    if (busy) return
    setBusy(person.id + ":" + key)
    const res = await api("/api/v1/users/" + person.id, { method: "PATCH", body })
    setBusy("")
    if (res.status === 200) load()
  }
  async function remove(person) {
    if (busy) return
    if (!window.confirm(t("users.removeConfirm"))) return
    setBusy(person.id + ":remove")
    const res = await api("/api/v1/users/" + person.id, { method: "DELETE" })
    setBusy("")
    if (res.status === 204) load()
  }
  return (
    <main class="page">
      <div class="row-actions">
        <h1>{t("users.title")}</h1>
        <button type="button" class="primary" onClick={() => { setError(""); setMessage(""); setForm({ username: "", display_name: "", password: "", is_admin: false }); setOpen(true) }}>{t("users.create")}</button>
      </div>
      {users.map((person) => {
        const locked = person.id === founding
        return (
          <div class="cardish" key={person.id}>
            <div class="row-actions">
              <div><b>{person.display_name}</b> <span class="note">@{person.username}{person.is_admin ? " · " + t("users.admin") : ""}{person.disabled ? " · " + t("users.disabled") : ""}</span></div>
            </div>
            <div class="dialog-actions">
              {person.is_admin
                ? <button type="button" class="ghost" disabled={locked || busy === person.id + ":admin"} onClick={() => patch(person, "admin", { is_admin: false })}>{t("users.demote")}</button>
                : <button type="button" class="ghost" disabled={busy === person.id + ":admin"} onClick={() => patch(person, "admin", { is_admin: true })}>{t("users.promote")}</button>}
              {person.disabled
                ? <button type="button" class="ghost" disabled={busy === person.id + ":disabled"} onClick={() => patch(person, "disabled", { disabled: false })}>{t("users.enable")}</button>
                : <button type="button" class="ghost" disabled={locked || busy === person.id + ":disabled"} onClick={() => patch(person, "disabled", { disabled: true })}>{t("users.disable")}</button>}
              <button type="button" class="ghost" disabled={locked || busy === person.id + ":remove"} onClick={() => remove(person)}>{t("users.remove")}</button>
            </div>
          </div>
        )
      })}
      {message && <p class="note">{message}</p>}
      {open && (
        <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) closeCreate() }}>
          <form class="panel" role="dialog" aria-modal="true" onSubmit={create}>
            <h2>{t("users.create")}</h2>
            <label class="field"><span>{t("users.username")}</span><input ref={loginField} value={form.username} autoFocus onInput={(e) => setForm({ ...form, username: e.currentTarget.value })} /></label>
            <label class="field"><span>{t("profile.displayName")}</span><input value={form.display_name} onInput={(e) => setForm({ ...form, display_name: e.currentTarget.value })} /></label>
            <label class="field"><span>{t("users.password")}</span><input type="password" value={form.password} onInput={(e) => setForm({ ...form, password: e.currentTarget.value })} /></label>
            <label class="check"><input type="checkbox" checked={form.is_admin} onChange={(e) => setForm({ ...form, is_admin: e.currentTarget.checked })} /> {t("users.admin")}</label>
            {error && <p class="error">{error}</p>}
            <div class="dialog-actions">
              <button type="button" class="ghost" onClick={closeCreate}>{t("common.cancel")}</button>
              <button class="primary" type="submit" disabled={busy === "create"}>{t("users.create")}</button>
            </div>
          </form>
        </div>
      )}
    </main>
  )
}
