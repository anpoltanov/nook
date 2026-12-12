# Family kanban — requirements

**Status: Approved.** Andrey has read this and approved it, including the review changes in this version: columns can be added, renamed, reordered, and removed; the done flag is never set by moving a card; descriptions and comments are Markdown; Wekan import has an admin screen as well as the CLI; deploy config is environment variables, including the published port and `NOOK_BASE_URL`. Defaults that were still open are accepted below.

Design notes for a private kanban for Andrey and his household (about ten people). It replaces Wekan. No repository exists yet; this is the spec to build from.

He already ships two shapes we should copy the *deploy* half of, and not the weight of:

- [sane_php_frontend](https://github.com/anpoltanov/sane_php_frontend) — Symfony, image `ghcr.io/anpoltanov/sane_php_frontend:latest`, GitHub Actions on `master`, Portainer compose.
- [finance-control](https://github.com/anpoltanov/finance-control) — Django, Postgres, a scheduler container, React PWA, Apache TLS on another host, HTTP on port 8080 inside the LAN. It also has a local MCP server that stays off the public container.

The kanban should feel as small as a single Go process. Finance-control’s extra database and extra container are the wrong template for ten people and one board server.

## Decisions

| Topic | Decision |
| --- | --- |
| Auth | Local accounts now. A session cookie for people, a bearer token for Open WebUI. OIDC (Authentik, Authelia, or similar) is a later add, behind the same user record. |
| Client | A PWA first. Web Push to the iPhone lock screen (iOS 16.4 or newer, icon on the Home Screen). A native iOS app is a later possibility. |
| Realtime | Yes. When one person moves or edits a card, the others see it without reloading. |
| Database | SQLite. It is the lightest option that still has transactions, backup as a file, and full-text search. HTTP handlers talk to a small store interface, and SQLite is the only implementation that ships. |
| Languages | English and Russian from the first commit. Chrome strings live in catalogs. Card text is stored as written, so a board can mix both. The language control lives in Settings, not on the board. |
| Look | Linen is the baseline. Light, Dark, and Auto. Auto follows the system theme and updates when the system changes. The choice is saved per user. |
| Name | **nook**. Repo and image slug `nook`. Decided. |
| Highlighting | Due date only. Overdue: red edge and a badge. Due today or within two days: amber edge. No tag-colored edge. A finished card keeps normal type and gets a small green check. It is not greyed and not washed green. Tag-colored edges, per-board rules, and “only my cards” are later options. |
| Layout | Columns and cards only. No swimlanes. Columns can be added, renamed, reordered, and removed. |
| Done flag | Set only by an explicit action: the person toggles it, or a model calls the API. Moving a card into a column never sets or clears `done`, whatever the column is called. |
| Epics | A card can be marked as an epic. Other cards link to it. Each child stays an ordinary card on a board, and that board may be a different one. The epic lists the links and how many children are done. Nothing is nested inside the parent. |
| AI writes | A model may create, edit, move, comment, and tick checklists. It may not delete or archive. |
| Accounts | The instance admin creates every account. No public signup. A board owner adds existing accounts to a board. |
| Notifications | The first version is Web Push plus the provider interface. ntfy is strictly a possible later provider. It is not built, not configured, and not required. |
| Wekan import | A full import is part of the first version: cards, files, comments, checklists, tags, members, assignees, due dates, done flags, custom fields, and epic links. |

The product name is **nook**. Examples below use that. The names that were considered are in `title-options.md`.

## Goals

- A fast board of columns and cards, with drag and drop, shared by the family, with a separate member list on each board.
- Cards that can carry a due date, a done flag, a title, tags, a description, checklists, assignees, an epic link, comments, attachments, and custom fields.
- Models on his own Open WebUI can read, create, edit, and move cards, as a named user, with that user’s board rights.
- Due dates, mentions, and assignments reach an iPhone lock screen.
- One container, one volume, Portainer, image on `ghcr.io`, built by GitHub Actions the way the SANE app is built.
- Idle memory low enough that this app is the quiet neighbor of finance-control, not another Postgres.

## Non-goals

- A hosted multi-tenant service, public signup, or anonymous boards.
- A full Wekan clone. Votes, poker, time-tracking, and card covers wait.
- Collaborative cursors inside the description. Live sync covers board state, not two people typing in one paragraph.
- A chat app. Telegram can appear later as one notification provider among others.
- Replacing Open WebUI. This app is a tool the models call.
- Offline editing in the first version. The shell can cache. Card data stays online, because live sync assumes a network.

## People and rights

Two layers.

**Instance.** An admin (Andrey) creates accounts. There is no public registration. Admin manages users and can move board ownership if someone is locked out. Admin does not silently read a board they are not a member of.

**Board.** Membership is explicit.

| Action | Owner | Editor | Commenter | Viewer |
| --- | --- | --- | --- | --- |
| Members, board settings, delete board | yes | | | |
| Lists, cards, tags, custom fields, epic links | yes | yes | | |
| Move cards, edit cards, attachments | yes | yes | | |
| Comments, tick checklist items | yes | yes | yes | |
| Read | yes | yes | yes | yes |

A card can have several assignees. Mentions and assignment notifications go to those people when they are board members.

An API token belongs to one user. It can do only what that user can do. Delete and archive are refused for every token. That is decided.

## Boards and lists

A board is columns of cards. There are no swimlanes.

- A **board** (“desk” in the brief) has members, tags, custom field definitions, and lists.
- **Lists** are the columns. They have an order and a title. A column is not a done-state. Naming one «Готово» does not change any card.
- An owner or editor can add a column (it lands at the end), rename it, and reorder columns by dragging the header. Left/right in the column menu is the same action for a keyboard.
- Removing a column: if it has no cards, confirm and delete it. If it has cards, the confirm asks which other column receives them. Confirming moves those cards to the end of that column, then deletes the empty column. Cancel leaves the board as it was. The last remaining column cannot be removed. Cards are not deleted with the column.
- Drag and drop moves a card from one list to another and does not touch `done`. The keyboard path is a list select on the card.
- Order is a fractional position, so a move rewrites one row.
- `done` changes only when the person toggles it, or when a model calls the API. A model still cannot delete or archive.
- Archive hides a card or a board. Hard delete of a card or a board is for owners and the admin. A model cannot do either.

## Cards

Stored on each card:

| Field | Notes |
| --- | --- |
| Title | Plain text, required. |
| Description | Markdown. See below. |
| Done | Boolean. Independent of which column the card is in. |
| Due date | A calendar day in the assignee’s zone, stored in UTC. Optional start date later. |
| Tags | Per board, name plus color. |
| Assignees | Zero or more members of that board. |
| Checklists | Several lists per card. Each item is text plus a done flag. |
| Epic link | Optional. See below. The card itself is never a container. |
| Comments | Author, time, the same Markdown as the description. `@name` mentions a member. |
| Attachments | Files on disk, metadata in SQLite. |
| Custom fields | Defined on the board, valued on the card. |

**Epics.** One card is the epic. Other cards point at it with `parent_id`. A child keeps its own list, due date, and assignees, and it may sit on a different board. Opening the epic shows those links and a count of how many children are done. Finishing every child does not finish the epic. A child cannot itself be an epic, so the link is one step deep. Checklists stay a lighter list on a single card. They are not links. Wekan checklists import as checklists. A Wekan parent link imports as this epic link.

**Custom fields, default to confirm:** text, number, date, checkbox, single select. Defined per board. Rich text and multi-select wait.

**Descriptions and comments** are Markdown, stored as the source the person typed. The dialect is CommonMark plus GitHub Flavored Markdown: tables, task lists, fenced code, strikethrough, and autolinks. `@name` mentions a board member and is resolved before render, only for names on that board.

One engine, on the server: [goldmark](https://github.com/yuin/goldmark) with its GFM extension (tables, strikethrough, linkify, task lists). It is the usual CommonMark library in Go, pure Go, no cgo. HTML is then passed through [bluemonday](https://github.com/microcosm-cc/bluemonday) with a UGC policy, plus the few tags goldmark emits for task-list checkboxes (disabled inputs only). Anything else is stripped. The browser never parses Markdown with a second library. Live preview is a short debounce against `POST /api/v1/preview/markdown`, which returns that same sanitized HTML.

Next to the description field and the comment field: a help button that opens a short cheat sheet (bold, italic, strike, code, fence, table, task list, link, `@mention`), and a write / preview toggle.

## How a card is highlighted

The first version highlights by due date only. A tag does not paint the card edge.

- If the card is not done and the due date is past, the left edge turns red and a small badge says it is overdue.
- If it is due today or within two days, the edge turns amber.
- Any other card keeps a neutral edge.

A finished card stays at full text color. The mark is a small green check beside the title. The card is not washed green and not faded. The left edge stays neutral, so red and amber keep meaning overdue and soon. A green hairline on that edge was the close alternative. It is readable, but then the edge means two things. A wash colors the whole done column and competes with those accents. Fading only the tags does not read as done. The Linen comparison shows all four.

Tags are pills filled with the tag’s own color. The label is light or dark so it stays readable on that fill. No leading dot. The same pill is used on the card and in the card dialog.

Other ideas stay visible in the Linen comparison and wait:

| Option | What it does |
| --- | --- |
| Due date and tag edge | The first version’s due colors, plus a left edge in the tag color when the date is not overdue or soon. |
| Tag color | Left edge from the tag only. Due dates stay text. |
| Rules | Per board: if tag X, or overdue, or assigned to me, or a checklist is unfinished, apply a style. Stored as rows, edited by the board owner. |
| Quiet | No due edge. Finished cards still use the green wash. |
| Focus | A toggle that fades every card not assigned to me. Mine keep the normal highlight. |

**Chosen for the first version:** due date only («только срок»), and a small green check for a finished card. The tag-colored edge is optional and later. Config that ships now is the due window (two days). A later `highlight_rules` table can hold `board_id`, a condition (`tag`, `overdue`, `assignee_me`, `checklist_open`), and a style, without changing the card row. A tag-edge flag on the board can turn that option on without a rules editor.

## Profile and settings

Both are real screens, opened from the user’s avatar. The board header has no language switch and no theme switch.

**Profile.** Display name, avatar, email, password change. Notification toggles per event (due, mention, assignment). The list of this user’s Web Push devices, with a way to remove one. API tokens for Open WebUI: create, show the secret once, revoke. A token still cannot delete or archive.

**Settings.** Theme: Light, Dark, or Auto. Auto follows `prefers-color-scheme` and updates when the system does. Language: English or Русский. Time zone. Time of day for the due push. All four are saved on the user.

## Import from Wekan

He has a working Wekan and can export when he wants. A full import is part of the first version. It must bring across cards, attachment files, comments, checklists, labels as tags, board members, assignees, due dates, done flags, custom fields, and parent links where Wekan has them.

One importer, two doors. The CLI and the admin screen call the same code. The screen is required, not a later extra.

```text
nook import wekan --json board.json --attachments /path/to/files --dry-run
nook import wekan --url https://wekan.example --token "$WEKAN_TOKEN" --board <id> --dry-run
```

**Admin screen.** An admin opens Import. They upload a board JSON and, if the files are not inside that export, point at an attachments directory or paste a Wekan URL and token. A mapping table lists each Wekan user and a nook account (or “create a disabled stub”). Dry run fills a report: counts, missing files, unmatched people. Apply is disabled until that report is clean or the admin has marked each missing file as skipped. While it runs, the screen shows progress (cards, then files). At the end, a summary: created, updated, files stored, files skipped, stubs. The Linen draft includes this screen.

The CLI is the same steps without the page.

**Dry run** writes nothing. It counts lists, cards, comments, checklist items, labels, members, custom fields, parent links, files found, and files missing. It names every unmatched person and every missing file. Apply stops while an attachment the export knows about has no bytes, unless that file is marked skipped in the report.

**Files.** The board JSON usually has attachment names and ids, not the bytes. The importer takes them from, in this order:

1. A directory of files, from the Wekan attachment store or saved from the API.
2. A live pull: Wekan base URL plus an admin token, and the importer downloads each file.
3. A Mongo dump, GridFS or the on-disk attachment path, when that is how this instance stores files.

He can export on demand, so the first two are the normal paths. The dump is there so a file the API will not hand over can still come across. All three belong in this tool. A full import includes the files.

**Swimlanes.** This app has none. Wekan rows are not imported as rows. Each card’s swimlane title is copied on as a tag, created on the board if needed. Wekan’s default swimlane, usually titled `Default`, is skipped so it does not tag every card. `--no-swimlane-tags` drops that step and keeps only real labels.

**Done.** Import sets `done` only from an explicit completion field in the export (`endAt` or the same). Sitting in a list named Done or Готово does not. After import, moving a card between columns still does not change `done`.

**People.** Match username, case-insensitive. A CSV can map a Wekan user id to a nook username. Anyone still unmatched becomes a disabled stub and is listed in the report. Assignees are kept. Board members become members after that map.

**Hierarchy.** A Wekan parent link becomes an epic link: the parent is marked epic, the child keeps its own list and gets `parent_id`. Checklists stay checklists.

**Again.** Every row stores `external_ref = wekan:<id>`. A second run updates those rows (text, due, done, list, tags, comments, checklists, fields, links, and file bytes when the source changed). It does not create a second copy.

**Skipped.** Activity log, votes, poker, spent time.

## Live sync

Required. Ten people, one board open in the kitchen and on a phone.

- Writes go through the normal API and commit in SQLite first.
- Each board has a monotonic version. After commit, the process publishes a small event: type, card id, version.
- Browsers subscribe with Server-Sent Events: `GET /api/v1/boards/:id/events`.
- The server keeps a short in-memory ring of recent events. A client that reconnects with `Last-Event-ID` catches up. If the ring no longer has that id, the client refetches the board.
- Conflict rule: the card has a `version`. A stale write gets 409 and the client refetches that card. Last committed write wins. No CRDT.
- Presence cursors and “X is typing” are out of scope.
- Apache in front must not buffer the event stream (`flushpackets=on`, `enablereuse=off` on that path).

SSE keeps one process and works through the Apache he already uses. A WebSocket is a later swap behind the same event hub if SSE proves awkward on that proxy.

## Open WebUI

His models must read, create, edit, and move cards. Two doors, one service layer, so they cannot drift:

1. **REST plus OpenAPI 3.1** at `/openapi.json`. This is the first wire-up. Open WebUI can register an OpenAPI tool server with a bearer token.
2. **MCP**, streamable HTTP at `/mcp`, same operations. Use this if that OWUI build speaks MCP natively. If it only speaks OpenAPI, the REST door is enough. Do not run a second copy of the rules in another language.

Token rules, learned from finance-control’s warning about a single shared MCP token:

- One token per kanban user. The model acts as that person and only on boards they belong to.
- The token is shown once. The database stores a hash and a short prefix.
- The public site can expose the API. The token is the lock. There is no master token in the compose file.
- Calls are written to a small audit row: user, token prefix, action, card id, time.

Tool list, kept short on purpose:

| Tool | What it does |
| --- | --- |
| `list_boards` | Boards this token can see. |
| `get_board` | Lists and a card summary. |
| `search_cards` | Title, description, comments. |
| `get_card` | Full card, including epic links. |
| `create_card` | Title, list, optional due, tags, assignees, body, optional epic parent. |
| `update_card` | Title, body, due, done, tags, assignees, custom fields. |
| `move_card` | List and position. |
| `link_card` | Set or clear the epic parent. |
| `add_comment` | Comment, with mention parsing. |
| `set_checklist_item` | Tick or edit one item. Add a checklist. |

Delete and archive are not tools. That is decided. Member changes are not tools either.

**Default for who holds a token:** Andrey’s OWUI uses Andrey’s token. Family members use the PWA. The same token machinery can later sit in someone else’s OWUI session without a redesign.

## Notifications

Events that push:

- A card is due (the person is an assignee, or they are the one who set it when there is no assignee).
- Someone `@mentions` them.
- Someone assigns them.

A scanner inside the same process runs about once a minute. There is no scheduler container. A `reminders_sent` row stops the same due date from firing twice. A durable outbox retries if a provider is down.

**iPhone path, decided: Web Push on the installed PWA.**

- iOS 16.4 and newer can deliver standard Web Push (VAPID) to a site that was added to the Home Screen and opened as a standalone app. A tab in Safari is not enough.
- The server holds the VAPID keypair on the data volume. Keys must survive redeploys or every phone has to subscribe again. Env vars can override the file.
- The phone subscribes from a button press, then Apple delivers via APNs. The lock screen shows the notification. Tapping it opens that card.
- The UI has to say this in Russian and English: Share → Add to Home Screen, then allow notifications. Without that step, iOS has nowhere to deliver.
- Focus and Low Power Mode can delay a push. Removing the Home Screen icon ends the subscription.

**Other gateways, for the pluggable layer:**

| Provider | Role |
| --- | --- |
| Web Push | The iPhone path above. Ships first. |
| ntfy | Later. Not in the first version. See below. |
| Gotify | Later. Strong on Android, weak as an iPhone lock-screen path. |
| Apprise | Later. A fan-out adapter. It does not reach a phone by itself. |
| Email, Telegram | Later providers behind the same interface. |

**What ntfy is.** ntfy is a small self-hosted server that delivers a notification to a phone app. The phone subscribes to a topic, and the official iOS app uses Apple push, so the lock screen works even when our site is not installed as an app. It is a push gateway, not a chat. It stays strictly a possible later provider: the first version does not talk to it, does not ship a topic, and does not need it running.

```text
type Provider interface {
    Name() string
    Send(ctx context.Context, d Delivery) error
}
```

`Delivery` is user, title, body, URL, urgency. Web Push is the only provider that ships. The interface is the slot ntfy, email, and Telegram would use later. Nothing in the first version calls ntfy.

**Default reminder schedule to confirm:** 09:00 in the user’s time zone on the due date. A separate “evening before” switch exists and starts off.

## Attachments

Files live on the volume, under `/data/files/<board>/<id>`, named by id. The original filename stays in SQLite. Downloads require a session or a token. No public object URLs.

**Default to confirm:** 25 MB per file. Images, PDF, text, and common office types. Phone photos are expected, video is not. No virus scanner in the first version.

## Languages

- Catalogs `en.json` and `ru.json`, wired before any screen is built. The user has a locale. The instance default is an open question (recommend `ru` for this household, with English one tap away).
- Russian plurals go through `Intl.PluralRules` (1 карточка, 2 карточки, 5 карточек). English plural logic will read as broken Russian.
- Dates and times use the user locale and time zone. Store UTC.
- Card titles, descriptions, comments, and tag names are user content. The language toggle does not translate them.
- Self-host **Inter** (it covers Cyrillic, including ё) and keep **Noto Sans** as the fallback. Do not depend on the iPhone having a particular font. Body line-height at least 1.45. Do not letter-space Russian labels; tracked small-caps that look fine in English fall apart on «Входящие» and «Ждём».
- Search uses SQLite FTS5 (`unicode61`). The index folds ё/Ё to е/Е. The visible text keeps the letter the person typed. A search for «теплый» finds «тёплый».

The design drafts in `docs/design/` use this rule: chrome follows the language toggle, cards stay in the language they were written in, and both scripts are on the board at once.

## Non-functional

| Target | Number |
| --- | --- |
| Idle RAM | ≤ 40 MB RSS for the process on an empty board, ≤ 80 MB with a few thousand cards and FTS |
| Image | ≤ 30 MB compressed, amd64, static binary |
| Idle CPU | About zero. No poll loop tighter than the one-minute reminder scan |
| Start | Serving HTTP in under 300 ms |
| Move | Under 30 ms server time on a local disk, board of 2,000 cards |
| UI | A board of 300 visible cards stays responsive. Virtualize a column past about 80 cards |
| Machine | Comfortable beside his other containers on one vCPU. Do not set a hard memory cap in compose; a big Wekan import can spike, and steady state is still small |
| Availability | One instance. A restart is fine. Live clients refetch |

**Security.** Argon2id passwords. Cookie session is `HttpOnly`, `Secure`, `SameSite=Lax`. Cookie mutations use a CSRF token. Bearer calls are exempt and are rate-limited. Login is rate-limited. Attachment paths cannot be influenced by the client. Security headers on by default. The first user is created from the container CLI, the same idea as `seed_user` on finance-control.

**Backup.** The volume holds `kanban.db`, the VAPID key, and `files/`. A `nook backup` command uses SQLite’s online backup so the copy is consistent without stopping the app. Restore is: stop, replace the volume contents, start. Off-site copy is an open question.

**Accessibility.** The move selects are the non-drag path. The card dialog traps focus and closes on Escape. Both themes meet ordinary contrast. Touch targets on the phone are at least 44 px. Honor `prefers-reduced-motion`. The document `lang` follows the UI locale.

## Stack

### Recommendation: Go, SQLite, Preact PWA

One static binary serves the API, the PWA, SSE, Web Push, and MCP. The UI is Preact, built with Vite and embedded with `go:embed`. The production image has no Node, no Redis, and no database container.

SQLite runs in WAL mode with a busy timeout of a few seconds. Ten people are one writer and a handful of readers. Pure-Go SQLite (`modernc.org/sqlite`) keeps `CGO_ENABLED=0`, which makes the GitHub Action a plain multi-stage Docker build and the image small. If a later measurement misses the RAM target, the store interface is the only thing that changes when swapping in `mattn/go-sqlite3`.

Preact is the UI because drag and drop, a card dialog, and two languages are a poor fit for a pile of server templates, and React would weigh more than this app needs. The finance-control frontend is React, so the component style will feel familiar, with a much smaller runtime.

**Trade-off.** Go is the language he does not already deploy. PHP (SANE) and Python (finance-control) are the ones in his hands. The payoff is the idle size: this app should sit under about 40 MB, while the Django + Postgres + scheduler stack cannot.

### Option B — FrankenPHP or Symfony, plus SQLite

This matches `sane_php_frontend`: he already maintains a Symfony app, a Dockerfile, and a GHCR workflow. A PHP port would be the fastest thing for him to edit at 1 a.m.

The cost is RAM and process count. PHP-FPM plus Apache, which is what SANE runs, sits well above the 40 MB target, and it usually brings a second service. FrankenPHP can fold PHP into one binary and is the only PHP shape worth considering against that target. It will still be heavier than Go, and the board UI is still a JavaScript build. Choose this if learning Go is what would stall the project.

### Option C — TypeScript (Hono on Bun) plus SQLite plus the same Preact UI

The official MCP SDK and the OpenAPI libraries are strongest in TypeScript. Bun’s SQLite is fast, and the UI work matches the React he already has on finance-control.

The cost is the idle process. A small Hono server on Bun or Node is typically several times the RAM of a Go binary, and the image is a runtime plus `node_modules` or a Bun binary. Choose this if the OWUI tools are the whole point and the memory number can move up toward 100 MB.

### Database, and the abstraction

SQLite is the choice, not a tie. Postgres is the right tool when a second process must share the data, which is why finance-control has it. Here the scanner, the API, and the SSE hub are the same process. A second database would add RAM and a backup story for no gain.

The abstraction is a Go interface the HTTP layer, the MCP layer, and the notifier all call (`LoadBoard`, `MoveCard`, `Search`, …). SQL stays in one SQLite file behind that interface. Tests use SQLite in memory. A Postgres implementation is a new file later, not a framework now.

Files are not BLOBs. The database stays a small file he can copy. Attachments are a directory on the same volume.

## Architecture

```text
iPhone PWA  ---- session cookie ----+
                                    |
Andrey's OWUI -- bearer token ------+-->  nook (one Go process)
                                    |       |-- SQLite  /data/kanban.db
                                    |       |-- files   /data/files
                                    |       |-- VAPID   /data/vapid.json
                                    |       |-- SSE hub (in memory)
                                    |       \-- Web Push --> Apple --> lock screen
                                    |
Existing Apache  -- HTTPS, reverse proxy to :8080
```

Suggested layout:

```text
cmd/nook/           main
internal/store/      interface + sqlite
internal/httpapi/    REST, openapi, sse
internal/mcp/        streamable HTTP, calls the same services
internal/notify/     scanner, outbox, webpush provider
internal/wekan/      JSON import
web/                 Preact source
locales/             en.json, ru.json
deploy/              Dockerfile, docker-compose.yml, apache vhost example
```

## Data model (sketch)

```text
users(id, username, display_name, password_hash, locale, tz, is_admin, disabled)
sessions(...)
api_tokens(id, user_id, name, prefix, token_hash, created_at, last_used_at)
boards(id, title, archived)
board_members(board_id, user_id, role)
lists(id, board_id, title, position)
cards(id, board_id, list_id, parent_id, is_epic, title, body_md,
      done, due_at, position, version, archived, created_by, external_ref,
      created_at, updated_at)
card_assignees(card_id, user_id)
tags(id, board_id, name, color)
card_tags(card_id, tag_id)
checklists(id, card_id, title, position)
checklist_items(id, checklist_id, title, done, position)
comments(id, card_id, user_id, body, created_at)
attachments(id, card_id, name, mime, bytes, path, created_by)
field_defs(id, board_id, name, kind, options_json, position)
field_values(card_id, field_id, value_json)
push_subs(id, user_id, endpoint, p256dh, auth)
channels(id, user_id, provider, config_json, enabled)
reminders_sent(card_id, user_id, kind, due_at)
outbox(id, user_id, kind, title, body, url, status, attempts, next_at)
audit(id, user_id, token_prefix, action, card_id, created_at)
```

Board version can live on `boards` as an integer bumped in the same transaction as the card write.

## API (sketch)

```text
POST /api/v1/auth/login|logout
GET  /api/v1/me
CRUD /api/v1/boards
GET  /api/v1/boards/:id                 whole board for the PWA
POST /api/v1/boards/:id/import/wekan
POST /api/v1/cards/:id/move             list, before, version
POST /api/v1/cards/:id/link             parent_id or null
PATCH /api/v1/cards/:id
POST /api/v1/cards/:id/comments
POST /api/v1/cards/:id/attachments
GET  /api/v1/boards/:id/events          SSE
GET  /openapi.json
POST /mcp
GET  /api/v1/push/vapid-public-key
POST /api/v1/push/subscribe
```

The PWA uses the cookie. OWUI uses `Authorization: Bearer`. Both call the same functions.

## Deploy and CI

Match the SANE workflow and the finance-control Portainer layout.

- GitHub Actions on push to `master`.
- Registry `ghcr.io`, tag `latest` only.
- `provenance: false` and `sbom: false`, and the attestation stays on GitHub (`push-to-registry: false`). His SANE workflow does this so GHCR does not fill up with extra untagged versions.
- Dockerfile multi-stage, `CGO_ENABLED=0`, distroless or scratch plus CA certificates and time zone data. Target `prod`.
- amd64, same as those images. arm64 is a buildx line later if the Portainer host is ARM.
- `deploy/compose.yml` lives in the GitHub repo. Portainer adds the stack from that repo (Git repository stack), not from a file copied by hand. The container listens on 8080. The published host port is `${NOOK_PORT:-8080}`.
- Every setting is an environment variable. No config file is required to boot. `NOOK_BASE_URL` is the public https origin (Web Push and links in notifications). It is not a question left open in this spec. Portainer stores the values as stack env.
- TLS stays on the Apache he already runs for finance-control. The container speaks HTTP on the LAN. Do not publish the host port to the internet. The finance README’s proxy table (trusted host, secure cookies, HSTS on Apache) applies the same way.
- After a successful image push, GitHub Actions calls the Portainer stack webhook (`PORTAINER_WEBHOOK_URL`, a GitHub secret) so the stack pulls `:latest` and recreates the container. The webhook is created once in the stack’s webhook setting in Portainer. If the secret is empty, the workflow still pushes the image and does not fail the build.
- First admin: `docker exec <container> /app/nook user add andrey --admin`.
- VAPID keys are created on first boot into `/data` if env does not supply them.

```yaml
services:
  nook:
    image: ghcr.io/anpoltanov/nook:latest
    ports:
      - "${NOOK_PORT:-8080}:8080"
    environment:
      NOOK_BASE_URL: ${NOOK_BASE_URL:?set the public https origin}
      TZ: ${TZ:-Europe/Moscow}
      DATA_DIR: /data
    volumes:
      - nook_data:/data
    restart: unless-stopped
volumes:
  nook_data:
```

`NOOK_BASE_URL` is set in the Portainer stack, for example `https://nook.example`. The hostname is configuration, not an open product question.

## MVP and later

**MVP, enough to leave Wekan:**

- Local accounts, board members, the four roles.
- Boards, lists you can add, rename, reorder, and remove, drag and drop, an explicit done flag, archive. No swimlanes. Moving a card does not change `done`.
- Epic links, as decided above.
- Card fields listed above, with the default custom-field types.
- English and Russian.
- Live sync via SSE.
- PWA, install hint for iOS, Web Push for due, mention, and assignment.
- Provider interface, with Web Push as the one that works.
- Per-user tokens, OpenAPI, MCP on the same actions.
- Full Wekan import, including attachment files, as specified above.
- Search.
- Docker image, GHCR, Portainer compose, Apache example, backup command.

**Later:**

- OIDC.
- ntfy, email, Telegram, Apprise, Gotify, as providers.
- A native iOS app, if the PWA push is not enough in daily use.
- Recurring cards.
- Offline editing.
- Card covers, time tracking, WIP limits.
- A Postgres store, only if he ever runs two app instances.

## Design drafts

Linen is the baseline. Columns only, cards in both languages, one epic whose children are ordinary cards.

- `docs/design/design-a-linen.html` — the board (column menu, add column), card dialog with Markdown help and preview, profile, settings, highlight comparison, and the admin import screen.
- `docs/design/README.md`
- `docs/design/archive/` — Paper and Ledger, kept as references, not part of the build.

## Accepted defaults

These were open and are now accepted.

| Topic | Accepted |
| --- | --- |
| Attachments | 25 MB. Images, PDF, text, office documents. No video. |
| Custom fields | Text, number, date, checkbox, single select. |
| Recurring cards | Not in the first version. |
| Offline editing | No. The PWA caches its shell. Board data needs the network. |
| Backup | The data volume plus `nook backup`. No Litestream unless he asks later. |
| Public URL | `NOOK_BASE_URL` in the stack env. Apache on the existing host terminates TLS. The app listens on HTTP inside the LAN. |
| License | MIT, same as `sane_php_frontend`. |
| Open WebUI | Only Andrey’s token is connected at first. Other people use the PWA. Tokens stay per user. |
| Due push | 09:00 in the user’s time zone on the due date. They can change the time in Settings. “Day before” exists and starts off. |
| Locale and zone | Russian UI, `Europe/Moscow`, each overridable in Settings. |

No open questions remain.
