import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import test from "node:test"
import { fileURLToPath } from "node:url"
import { h } from "preact"
import { render } from "preact-render-to-string"
import { createServer } from "vite"
import preact from "@preact/preset-vite"

const root = fileURLToPath(new URL(".", import.meta.url))
const server = await createServer({
  root,
  plugins: [preact()],
  server: { middlewareMode: true },
  appType: "custom",
  logLevel: "error",
})
const pages = await server.ssrLoadModule("/src/pages.jsx")
const board = await server.ssrLoadModule("/src/board.jsx")

test("boards list shows a spinner until the boards arrive", () => {
  const html = render(h(pages.BoardList, { go() {}, locale: "en" }))
  assert.match(html, /class="spinner"/)
  assert.doesNotMatch(html, /class="board-list"/)
})

test("people shows a spinner and does not render the account form yet", () => {
  const html = render(h(pages.People, { locale: "en" }))
  assert.match(html, /class="spinner"/)
  assert.doesNotMatch(html, /<form/)
})

test("profile tokens show a spinner until they arrive", () => {
  const html = render(h(pages.Profile, {
    user: { display_name: "Ada", email: "", timezone: "UTC", theme: "auto" },
    onUser() {},
    locale: "en",
  }))
  assert.match(html, /class="spinner"/)
  assert.doesNotMatch(html, /profile\.tokenEmpty/)
})

test("add column opens a dialog and focuses the name", () => {
  const html = render(h(board.AddColumnDialog, { onClose() {}, onCreate() {} }))
  assert.match(html, /role="dialog"/)
  assert.match(html, /autofocus/i)
  assert.match(html, /column\.name/)
  assert.doesNotMatch(html, /class="add-col"/)
})

test("adding a person is a dialog, not an inline form", () => {
  const jsx = readFileSync(new URL("./src/pages.jsx", import.meta.url), "utf8")
  const people = jsx.slice(jsx.indexOf("export function People"))
  assert.match(people, /role="dialog"/)
  assert.match(people, /autoFocus/)
  assert.doesNotMatch(people, /<form class="sec"/)
})

test("add checklist is a button until the name field opens", () => {
  const jsx = readFileSync(new URL("./src/board.jsx", import.meta.url), "utf8")
  const block = jsx.slice(jsx.indexOf("function Checklists"), jsx.indexOf("function commentTime"))
  assert.match(block, /addingList/)
  assert.match(block, /checklist\.add/)
  assert.match(block, /common\.cancel/)
  assert.match(block, /class="dialog-actions"/)
  assert.doesNotMatch(block, /<label class="field"><span>\{t\("checklist\.name"\)\}/)
})

test("new comment compose sits at the top behind a button", () => {
  const jsx = readFileSync(new URL("./src/board.jsx", import.meta.url), "utf8")
  const block = jsx.slice(jsx.indexOf("function Comments"), jsx.indexOf("function TagPills"))
  const add = block.indexOf("setAdding(true)")
  const list = block.indexOf("comments.map")
  assert.match(block, /adding/)
  assert.match(block, /comment-add/)
  assert.match(block, /common\.cancel/)
  assert.ok(add > -1 && list > -1 && add < list)
})

test("profile password and token forms stay behind a button", () => {
  const jsx = readFileSync(new URL("./src/pages.jsx", import.meta.url), "utf8")
  const profile = jsx.slice(jsx.indexOf("export function Profile"), jsx.indexOf("export function People"))
  assert.match(profile, /passwordOpen/)
  assert.match(profile, /tokenOpen/)
  assert.match(profile, /profile\.changePassword/)
})

test("the board bar does not sit above the account menu", () => {
  const css = readFileSync(new URL("./src/styles.css", import.meta.url), "utf8")
  const top = css.match(/\.top\s*\{[^}]+\}/)
  const menu = css.match(/\.menu\s*\{[^}]+\}/)
  const bar = css.match(/\.board-bar\s*\{[^}]+\}/)
  assert.ok(top && menu && bar)
  assert.match(top[0], /z-index:\s*40/)
  assert.match(menu[0], /z-index:\s*50/)
  assert.match(bar[0], /z-index:\s*4/)
  const jsx = readFileSync(new URL("./src/board.jsx", import.meta.url), "utf8")
  assert.doesNotMatch(jsx, /class="top board-bar"/)
  assert.match(jsx, /useDismiss\(cardMenu/)
})

test("selected tags use the same-size filled versus outline state", () => {
  const css = readFileSync(new URL("./src/styles.css", import.meta.url), "utf8")
  assert.match(css, /button\.pill\s*\{[^}]*border-color:\s*var\(--pill/)
  assert.match(css, /button\.pill\[aria-pressed="true"\]\s*\{[^}]*background:\s*var\(--pill/)
})

test("column titles are ink, not the muted header color", () => {
  const css = readFileSync(new URL("./src/styles.css", import.meta.url), "utf8")
  const block = css.match(/\.col-title\s*\{[^}]+\}/)
  assert.ok(block, "missing .col-title")
  assert.match(block[0], /color:\s*var\(--ink\)/)
  assert.match(block[0], /font-size:\s*14px/)
  const jsx = readFileSync(new URL("./src/board.jsx", import.meta.url), "utf8")
  assert.match(jsx, /class="col-title"/)
  assert.doesNotMatch(jsx, /rename-input add-col/)
})

test.after(async () => {
  await server.close()
})
