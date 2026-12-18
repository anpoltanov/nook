let strings = {}
let locale = "en"

export function t(key) {
  return strings[key] || key
}

export function lang() {
  return locale
}

export async function loadLocale(next) {
  const code = next === "ru" ? "ru" : "en"
  const res = await fetch("/api/v1/i18n/" + code)
  if (!res.ok) return
  strings = await res.json()
  locale = code
  document.documentElement.lang = code
}

export function moveCardsText(n) {
  const rule = new Intl.PluralRules(locale).select(n)
  const key = rule === "one" ? "column.moveOne" : rule === "few" ? "column.moveFew" : "column.moveMany"
  return t(key).replaceAll("{n}", String(n))
}

export function dueLabel(iso, timeZone) {
  if (!iso) return ""
  const today = dayInZone(new Date(), timeZone)
  const diff = dayNumber(iso) - dayNumber(today)
  if (diff === 0) return t("card.today")
  if (diff === 1) return t("card.tomorrow")
  if (diff === -1) return t("card.yesterday")
  const [y, m, d] = iso.split("-").map(Number)
  return new Intl.DateTimeFormat(locale, { month: "short", day: "numeric", timeZone: "UTC" }).format(new Date(Date.UTC(y, m - 1, d, 12)))
}

export function dueState(iso, done, timeZone) {
  if (!iso || done) return ""
  const today = dayInZone(new Date(), timeZone)
  const diff = dayNumber(iso) - dayNumber(today)
  if (diff < 0) return "over"
  if (diff <= 2) return "soon"
  return ""
}

function dayInZone(date, timeZone) {
  try {
    return new Intl.DateTimeFormat("en-CA", {
      timeZone: timeZone || "UTC",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(date)
  } catch {
    return new Intl.DateTimeFormat("en-CA", { timeZone: "UTC", year: "numeric", month: "2-digit", day: "2-digit" }).format(date)
  }
}

function dayNumber(iso) {
  return Date.parse(iso + "T00:00:00Z")
}

export function applyTheme(pref) {
  const choice = pref === "light" || pref === "dark" || pref === "auto" ? pref : "auto"
  const dark = window.matchMedia("(prefers-color-scheme: dark)").matches
  const resolved = choice === "auto" ? (dark ? "dark" : "light") : choice
  document.documentElement.dataset.theme = resolved
  document.documentElement.style.colorScheme = resolved
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) meta.setAttribute("content", resolved === "dark" ? "#101114" : "#f3f4f7")
  try { localStorage.setItem("nook-theme", choice) } catch (e) {}
}

export function watchTheme(getPref) {
  const media = window.matchMedia("(prefers-color-scheme: dark)")
  const onChange = () => {
    if (getPref() === "auto") applyTheme("auto")
  }
  media.addEventListener("change", onChange)
  return () => media.removeEventListener("change", onChange)
}
