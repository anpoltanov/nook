import { useEffect, useState } from "preact/hooks"
import { api } from "./api.js"
import { applyTheme, t } from "./i18n.js"

const ZONES = ["UTC", "Europe/Moscow", "Europe/Kaliningrad", "Europe/Samara", "Asia/Yekaterinburg", "Asia/Omsk", "Asia/Krasnoyarsk", "Asia/Irkutsk", "Asia/Yakutsk", "Asia/Vladivostok", "Europe/Berlin", "Europe/Helsinki", "America/New_York"]

export function Login({ onDone }) {
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState("")
  async function submit(e) {
    e.preventDefault()
    setError("")
    const res = await api("/api/v1/auth/login", { method: "POST", body: { username, password } })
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
        <button class="primary" type="submit">{t("login.submit")}</button>
      </form>
    </div>
  )
}

export function Setup({ onDone }) {
  const [username, setUsername] = useState("")
  const [display, setDisplay] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState("")
  async function submit(e) {
    e.preventDefault()
    const res = await api("/api/v1/setup", { method: "POST", body: { username, password, display_name: display } })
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
        <button class="primary" type="submit">{t("setup.submit")}</button>
      </form>
    </div>
  )
}

export function BoardList({ go, locale }) {
  const [boards, setBoards] = useState([])
  const [title, setTitle] = useState("")
  const [error, setError] = useState("")
  useEffect(() => {
    api("/api/v1/boards").then((res) => { if (res.status === 200) setBoards(res.data.boards || []) })
  }, [locale])
  async function create(e) {
    e.preventDefault()
    const res = await api("/api/v1/boards", { method: "POST", body: { title } })
    if (res.status === 201) go("/boards/" + res.data.id)
    else setError(res.data?.field ? t("error.validation") : t("error.generic"))
  }
  return (
    <main class="page">
      <h1>{t("boards.title")}</h1>
      {boards.length === 0 && <p class="lede">{t("boards.empty")}</p>}
      <div class="board-list">
        {boards.map((board) => (
          <button type="button" class="board-link" key={board.id} onClick={() => go("/boards/" + board.id)}>
            <b>{board.title}</b><span class="note">{board.role}</span>
          </button>
        ))}
      </div>
      <form class="sec" onSubmit={create}>
        <h2>{t("boards.create")}</h2>
        <label class="field"><span>{t("boards.name")}</span><input value={title} onInput={(e) => setTitle(e.currentTarget.value)} /></label>
        {error && <p class="error">{error}</p>}
        <button class="primary" type="submit">{t("boards.create")}</button>
      </form>
    </main>
  )
}

export function Settings({ user, onUser, locale }) {
  const zones = ZONES.includes(user.timezone) ? ZONES : [user.timezone, ...ZONES]
  async function save(patch) {
    const res = await api("/api/v1/me", { method: "PATCH", body: patch })
    if (res.status === 200) await onUser(res.data)
  }
  return (
    <main class="page">
      <h1>{t("settings.title")}</h1>
      <p class="lede">{t("settings.lead")}</p>
      <section class="sec">
        <h2>{t("settings.theme")}</h2>
        <div class="seg" role="group">
          {["light", "dark", "auto"].map((id) => (
            <button type="button" key={id} aria-pressed={user.theme === id} onClick={() => { applyTheme(id); save({ theme: id }) }}>{t("settings.theme." + id)}</button>
          ))}
        </div>
      </section>
      <section class="sec">
        <h2>{t("settings.language")}</h2>
        <div class="seg" role="group">
          <button type="button" aria-pressed={locale === "en"} onClick={() => save({ locale: "en" })}>English</button>
          <button type="button" aria-pressed={locale === "ru"} onClick={() => save({ locale: "ru" })}>Русский</button>
        </div>
      </section>
      <label class="field sec"><span>{t("settings.timezone")}</span>
        <select value={user.timezone} onChange={(e) => save({ timezone: e.currentTarget.value })}>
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
  useEffect(() => {
    api("/api/v1/me/tokens").then((res) => { if (res.status === 200) setTokens(res.data.tokens || []) })
  }, [locale])
  async function saveProfile(e) {
    e.preventDefault()
    setError("")
    const res = await api("/api/v1/me", { method: "PATCH", body: { display_name: name, email } })
    if (res.status === 200) { await onUser(res.data); setMessage(t("settings.saved")) }
    else setError(t("error.validation"))
  }
  async function savePassword(e) {
    e.preventDefault()
    setError("")
    setMessage("")
    if (next !== again) { setError(t("profile.passwordMismatch")); return }
    const res = await api("/api/v1/me/password", { method: "POST", body: { current_password: current, new_password: next } })
    if (res.status === 204) { setMessage(t("profile.passwordChanged")); setCurrent(""); setNext(""); setAgain("") }
    else if (res.data?.field === "current_password") setError(t("profile.passwordWrong"))
    else setError(t("error.validation"))
  }
  async function createToken(e) {
    e.preventDefault()
    const res = await api("/api/v1/me/tokens", { method: "POST", body: { name: tokenName } })
    if (res.status === 201) {
      setFresh(res.data.token)
      setTokenName("")
      setTokens((list) => [...list, { ...res.data, token: undefined }])
    } else setError(t("error.validation"))
  }
  async function revoke(id) {
    const res = await api("/api/v1/me/tokens/" + id, { method: "DELETE" })
    if (res.status === 204) setTokens((list) => list.filter((item) => item.id !== id))
  }
  return (
    <main class="page">
      <h1>{t("profile.title")}</h1>
      <p class="lede">{t("profile.lead")}</p>
      <form onSubmit={saveProfile}>
        <div class="grid2">
          <label class="field"><span>{t("profile.displayName")}</span><input value={name} onInput={(e) => setName(e.currentTarget.value)} /></label>
          <label class="field"><span>{t("profile.email")}</span><input type="email" value={email} onInput={(e) => setEmail(e.currentTarget.value)} /></label>
        </div>
        <button class="primary" type="submit">{t("common.save")}</button>
      </form>
      <form class="sec" onSubmit={savePassword}>
        <h2>{t("profile.newPassword")}</h2>
        <div class="grid2">
          <label class="field"><span>{t("profile.currentPassword")}</span><input type="password" autocomplete="current-password" value={current} onInput={(e) => setCurrent(e.currentTarget.value)} /></label>
          <label class="field"><span>{t("profile.newPassword")}</span><input type="password" autocomplete="new-password" value={next} onInput={(e) => setNext(e.currentTarget.value)} /></label>
        </div>
        <label class="field"><span>{t("profile.again")}</span><input type="password" autocomplete="new-password" value={again} onInput={(e) => setAgain(e.currentTarget.value)} /></label>
        <button class="ghost" type="submit">{t("common.save")}</button>
      </form>
      {message && <p class="note">{message}</p>}
      {error && <p class="error">{error}</p>}
      <section class="sec">
        <h2>{t("profile.tokens")}</h2>
        {tokens.length === 0 && <p class="note">{t("profile.tokenEmpty")}</p>}
        {tokens.map((token) => (
          <div class="cardish row-actions" key={token.id}>
            <div><b>{token.name}</b><br /><small>{token.prefix}…</small></div>
            <button type="button" class="ghost" onClick={() => revoke(token.id)}>{t("profile.tokenRevoke")}</button>
          </div>
        ))}
        {fresh && <p class="token-once">{t("profile.tokenOnce")}<br />{fresh}</p>}
        <form onSubmit={createToken}>
          <label class="field"><span>{t("profile.tokenName")}</span><input value={tokenName} onInput={(e) => setTokenName(e.currentTarget.value)} /></label>
          <button class="ghost" type="submit">{t("profile.tokenCreate")}</button>
        </form>
      </section>
    </main>
  )
}

export function People({ locale }) {
  const [users, setUsers] = useState([])
  const [form, setForm] = useState({ username: "", display_name: "", password: "", is_admin: false })
  const [message, setMessage] = useState("")
  const [error, setError] = useState("")
  function load() {
    api("/api/v1/users").then((res) => { if (res.status === 200) setUsers(res.data.users || []) })
  }
  useEffect(load, [locale])
  async function create(e) {
    e.preventDefault()
    setError("")
    const res = await api("/api/v1/users", { method: "POST", body: form })
    if (res.status === 201) { setMessage(t("users.created")); setForm({ username: "", display_name: "", password: "", is_admin: false }); load() }
    else setError(t("error.validation"))
  }
  return (
    <main class="page">
      <h1>{t("users.title")}</h1>
      {users.map((person) => (
        <div class="cardish" key={person.id}><b>{person.display_name}</b> <span class="note">@{person.username}{person.is_admin ? " · " + t("users.admin") : ""}{person.disabled ? " · " + t("users.disabled") : ""}</span></div>
      ))}
      <form class="sec" onSubmit={create}>
        <h2>{t("users.create")}</h2>
        <label class="field"><span>{t("users.username")}</span><input value={form.username} onInput={(e) => setForm({ ...form, username: e.currentTarget.value })} /></label>
        <label class="field"><span>{t("profile.displayName")}</span><input value={form.display_name} onInput={(e) => setForm({ ...form, display_name: e.currentTarget.value })} /></label>
        <label class="field"><span>{t("users.password")}</span><input type="password" value={form.password} onInput={(e) => setForm({ ...form, password: e.currentTarget.value })} /></label>
        <label class="check"><input type="checkbox" checked={form.is_admin} onChange={(e) => setForm({ ...form, is_admin: e.currentTarget.checked })} /> {t("users.admin")}</label>
        {message && <p class="note">{message}</p>}
        {error && <p class="error">{error}</p>}
        <button class="primary" type="submit">{t("users.create")}</button>
      </form>
    </main>
  )
}
