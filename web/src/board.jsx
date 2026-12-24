import { useEffect, useRef, useState } from "preact/hooks"
import { api } from "./api.js"
import { dueLabel, dueState, lang, moveCardsText, t } from "./i18n.js"
import { holdUntil, Spinner, useDismiss } from "./ui.jsx"

const COLORS = ["#3c4f8a", "#a85b45", "#2f6f55", "#6d4c7d"]
const TAG_COLORS = ["#c4b5fd", "#f5b5a8", "#9ed9b4", "#efd27a", "#9ec9f2", "#efb3dc", "#8fd9d2", "#f0c48a"]

export function BoardPage({ id, user, locale, go }) {
  const [board, setBoard] = useState(null)
  const [missing, setMissing] = useState(false)
  const [query, setQuery] = useState("")
  const [menu, setMenu] = useState(null)
  const [renaming, setRenaming] = useState(null)
  const [ask, setAsk] = useState(null)
  const [dialog, setDialog] = useState(null)
  const [drag, setDrag] = useState(null)
  const [dropList, setDropList] = useState(null)
  const [invite, setInvite] = useState(false)
  const [adding, setAdding] = useState(false)
  const [archiveOpen, setArchiveOpen] = useState(false)
  const [tagsOpen, setTagsOpen] = useState(false)
  const [fieldsOpen, setFieldsOpen] = useState(false)
  const [boardMenu, setBoardMenu] = useState(false)
  const [renameBoard, setRenameBoard] = useState(false)
  const [hits, setHits] = useState(null)
  const boardMenuRef = useRef(null)
  const [boardBusy, setBoardBusy] = useState("")
  const loadGen = useRef(0)
  const shown = useRef(false)
  const loadRef = useRef(null)
  const searchGen = useRef(0)
  const addGen = useRef(0)
  const cancelRename = useRef(false)
  const dragRef = useRef(null)

  async function load() {
    const gen = ++loadGen.current
    const started = Date.now()
    const first = !shown.current
    const res = await api("/api/v1/boards/" + id)
    if (gen !== loadGen.current) return
    if (res.status === 401) return
    if (first) await holdUntil(started)
    if (gen !== loadGen.current) return
    if (res.status === 200) { shown.current = true; setBoard(res.data); setMissing(false) }
    else if (res.status === 404) setMissing(true)
  }
  loadRef.current = load
  useEffect(() => { shown.current = false; load() }, [id, locale])
  useEffect(() => {
    const q = query.trim()
    const gen = ++searchGen.current
    setHits(null)
    if (!q) return
    const timer = setTimeout(async () => {
      const res = await api("/api/v1/boards/" + id + "/search?q=" + encodeURIComponent(q), { quiet: true })
      if (gen !== searchGen.current) return
      if (res.status === 200) setHits(new Set(res.data.card_ids || []))
      else setHits(null)
    }, 200)
    return () => clearTimeout(timer)
  }, [query, id, board && board.version])

  useEffect(() => {
    const source = new EventSource("/api/v1/boards/" + id + "/events")
    let timer
    const refresh = () => {
      clearTimeout(timer)
      timer = setTimeout(() => loadRef.current(), 40)
    }
    const types = ["card.created", "card.updated", "card.moved", "column.added", "column.updated", "column.moved", "column.removed", "board.updated", "resync"]
    types.forEach((type) => source.addEventListener(type, refresh))
    return () => { clearTimeout(timer); source.close() }
  }, [id])

  useEffect(() => {
    if (menu == null && ask == null && !archiveOpen) return
    function down(event) {
      if (event.target.closest?.(".menu-anchor, .backdrop")) return
      setMenu(null)
      setAsk(null)
      setArchiveOpen(false)
    }
    document.addEventListener("pointerdown", down)
    return () => document.removeEventListener("pointerdown", down)
  }, [menu, ask, archiveOpen])
  useDismiss(boardMenu, boardMenuRef, () => setBoardMenu(false))

  useEffect(() => {
    function onKey(e) {
      if (e.key === "/" && !typing(e.target)) {
        e.preventDefault()
        document.getElementById("q")?.focus()
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [])

  useEffect(() => {
    if (!board) return
    if (board.role === "owner" || board.role === "editor") return
    addGen.current += 1
    setAdding(false)
  }, [board])

  if (missing) return <main class="page"><p>{t("error.forbidden")}</p></main>
  if (!board) return <main><Spinner /></main>

  const canEdit = board.role === "owner" || board.role === "editor"
  const canOwn = board.role === "owner" || user.is_admin
  const needle = query.trim().toLowerCase()

  async function addColumn(title) {
    const gen = addGen.current
    const name = title.trim()
    if (!name) return
    const res = await api("/api/v1/boards/" + id + "/lists", { method: "POST", body: { title: name } })
    if (res.status === 201) load()
    if (gen !== addGen.current) return
    if (res.status === 201) setAdding(false)
  }

  function closeAdd() {
    addGen.current += 1
    setAdding(false)
  }

  async function rename(column, title) {
    const res = await api("/api/v1/lists/" + column.id, { method: "PATCH", body: { title } })
    setRenaming(null)
    if (res.status === 200) load()
  }

  async function shift(column, direction) {
    const lists = board.lists
    const index = lists.findIndex((item) => item.id === column.id)
    const target = index + direction
    if (target < 0 || target >= lists.length) return
    const before = direction < 0 ? lists[target].id : (lists[target + 1] ? lists[target + 1].id : null)
    const res = await api("/api/v1/lists/" + column.id + "/move", { method: "POST", body: { before_id: before } })
    setMenu(null)
    if (res.status === 200) load()
  }

  async function removeColumn(column, target) {
    const res = await api("/api/v1/lists/" + column.id + "/remove", {
      method: "POST",
      body: target ? { target_list_id: target } : {},
    })
    setAsk(null)
    setMenu(null)
    if (res.status === 200) load()
  }

  function onPointerDown(event, card) {
    if (!canEdit || event.button !== 0) return
    const startX = event.clientX
    const startY = event.clientY
    let moved = false
    function move(ev) {
      if (!moved && (ev.clientX - startX) ** 2 + (ev.clientY - startY) ** 2 < 16) return
      if (!moved) {
        document.body.classList.add("is-dragging")
        window.getSelection()?.removeAllRanges()
      }
      moved = true
      dragRef.current = card
      setDrag({ card, x: ev.clientX, y: ev.clientY })
      const under = document.elementFromPoint(ev.clientX, ev.clientY)
      const list = under?.closest?.("[data-list]")
      setDropList(list ? Number(list.dataset.list) : null)
    }
    function finish(ev, commit) {
      window.removeEventListener("pointermove", move)
      window.removeEventListener("pointerup", up)
      window.removeEventListener("pointercancel", cancel)
      document.body.classList.remove("is-dragging")
      setDrag(null)
      setDropList(null)
      dragRef.current = null
      if (!commit || !moved) {
        if (commit && !moved) setDialog(card)
        return
      }
      const under = document.elementFromPoint(ev.clientX, ev.clientY)
      const list = under?.closest?.("[data-list]")
      if (!list) return
      const listId = Number(list.dataset.list)
      let before = null
      const nodes = [...list.querySelectorAll("[data-card]")].filter((node) => node.dataset.card !== String(card.id))
      for (const node of nodes) {
        const box = node.getBoundingClientRect()
        if (ev.clientY < box.top + box.height / 2) { before = Number(node.dataset.card); break }
      }
      moveCard(card, listId, before)
    }
    function up(ev) { finish(ev, true) }
    function cancel() { finish(null, false) }
    window.addEventListener("pointermove", move)
    window.addEventListener("pointerup", up)
    window.addEventListener("pointercancel", cancel)
  }

  async function moveCard(card, listId, before) {
    const res = await api("/api/v1/cards/" + card.id + "/move", {
      method: "POST",
      body: { list_id: listId, before_id: before, version: card.version },
    })
    if (res.status === 200 || res.status === 409) load()
  }

  return (
    <main>
      <div class="board-bar">
        <div class="board-heading">
          <h1 class="board-name">{board.title}</h1>
          {(canEdit || canOwn || (board.archived_cards || []).length > 0) && (
            <span class="menu-anchor" ref={boardMenuRef}>
              <button type="button" class="icon" aria-label={t("board.menu")} aria-expanded={boardMenu} onClick={() => setBoardMenu((v) => !v)}>⋯</button>
              {boardMenu && (
                <div class="colmenu">
                  {canOwn && <button type="button" onClick={() => { setBoardMenu(false); setRenameBoard(true) }}>{t("board.rename")}</button>}
                  {canEdit && <button type="button" onClick={() => { setBoardMenu(false); setTagsOpen(true) }}>{t("tags.title")}</button>}
                  {canEdit && <button type="button" onClick={() => { setBoardMenu(false); setFieldsOpen(true) }}>{t("fields.title")}</button>}
                  {(board.archived_cards || []).length > 0 && (
                    <button type="button" onClick={() => { setBoardMenu(false); setArchiveOpen(true) }}>{t("card.archived")} ({board.archived_cards.length})</button>
                  )}
                  {canOwn && (
                    <button type="button" disabled={boardBusy === "archive"} onClick={async () => {
                      if (boardBusy) return
                      setBoardBusy("archive")
                      const res = await api("/api/v1/boards/" + id + "/archive", { method: "POST", body: { archived: !board.archived } })
                      setBoardBusy("")
                      setBoardMenu(false)
                      if (res.status === 204) load()
                    }}>{board.archived ? t("board.restore") : t("board.archive")}</button>
                  )}
                  {canOwn && (
                    <button type="button" disabled={boardBusy === "delete"} onClick={async () => {
                      if (boardBusy || !window.confirm(t("boards.deleteConfirm"))) return
                      setBoardBusy("delete")
                      const res = await api("/api/v1/boards/" + id, { method: "DELETE" })
                      setBoardBusy("")
                      setBoardMenu(false)
                      if (res.status === 204) go("/")
                    }}>{t("board.delete")}</button>
                  )}
                </div>
              )}
            </span>
          )}
        </div>
        <input id="q" class="search" placeholder={t("board.search")} value={query} autocomplete="off" onInput={(e) => setQuery(e.currentTarget.value)} />
        <div class="who">
          {board.members.map((member) => (
            <span class="av" key={member.user_id} title={member.display_name} style={{ background: COLORS[member.user_id % COLORS.length] }}>
              {initial(member)}
            </span>
          ))}
        </div>
        {board.role === "owner" && <button type="button" class="ghost" aria-label={t("board.addMember")} onClick={() => setInvite(true)}>+</button>}
      </div>
      {board.archived && <p class="banner">{t("board.archived")}</p>}
      <div class="cols">
        {board.lists.map((column) => {
          const cards = (column.cards || []).filter((card) => !needle || (hits ? hits.has(card.id) : card.title.toLowerCase().includes(needle)))
          return (
            <section class={"col" + (dropList === column.id ? " drop" : "")} data-list={column.id} key={column.id}>
              <div class="col-h">
                {renaming === column.id
                  ? <input class="rename-input" defaultValue={column.title} aria-label={column.title} autoFocus onKeyDown={(e) => {
                    if (e.key === "Enter") e.currentTarget.blur()
                    if (e.key === "Escape") { cancelRename.current = true; setRenaming(null) }
                  }} onBlur={(e) => { if (cancelRename.current) { cancelRename.current = false; return } rename(column, e.currentTarget.value) }} />
                  : <span class="col-title">{column.title}</span>}
                <span class="menu-anchor col-tools">
                  <b>{(column.cards || []).length}</b>
                  {canEdit && <button type="button" class="icon" aria-label={t("column.menu")} onClick={() => { setMenu(menu === column.id ? null : column.id); setAsk(null) }}>⋯</button>}
                  {menu === column.id && (
                    <div class="colmenu">
                      <button type="button" onClick={() => { setRenaming(column.id); setMenu(null) }}>{t("column.rename")}</button>
                      <button type="button" onClick={() => shift(column, -1)}>{t("column.moveLeft")}</button>
                      <button type="button" onClick={() => shift(column, 1)}>{t("column.moveRight")}</button>
                      <button type="button" onClick={() => { setAsk(column.id); setMenu(null) }}>{t("column.delete")}</button>
                    </div>
                  )}
                  {ask === column.id && (
                    <div class="colask">
                      <p>{(column.cards || []).length ? moveCardsText(column.cards.length) : t("column.deleteEmpty")}</p>
                      {(column.cards || []).length > 0 && (
                        <select data-target={column.id} defaultValue="">
                          <option value="" disabled>{t("column.target")}</option>
                          {board.lists.filter((item) => item.id !== column.id).map((item) => <option value={item.id} key={item.id}>{item.title}</option>)}
                        </select>
                      )}
                      <button type="button" onClick={() => {
                        const select = document.querySelector(`[data-target="${column.id}"]`)
                        const target = select && select.value ? Number(select.value) : null
                        if ((column.cards || []).length && !target) return
                        removeColumn(column, target)
                      }}>{t("common.delete")}</button>
                      <button type="button" onClick={() => setAsk(null)}>{t("common.cancel")}</button>
                    </div>
                  )}
                </span>
              </div>
              {canEdit && <button type="button" class="add-card" onClick={() => setDialog({ creating: true, list_id: column.id, title: "", body_md: "", done: false, due_on: "", version: 0 })}>{t("card.new")}</button>}
              <div>
                {cards.map((card) => <CardView key={card.id} card={card} canEdit={canEdit} timeZone={user.timezone} onPointerDown={onPointerDown} onOpen={setDialog} />)}
              </div>
              {cards.length === 0 && <div class="empty">{t("column.empty")}</div>}
            </section>
          )
        })}
        {canEdit && <button type="button" class="add-col" onClick={() => setAdding(true)}>{t("board.addColumn")}</button>}
      </div>
      {adding && canEdit && <AddColumnDialog onClose={closeAdd} onCreate={addColumn} />}
      {drag && (
        <div class="card drag-ghost" style={{ left: drag.x, top: drag.y }}>
          <h3><span>{drag.card.title}</span></h3>
        </div>
      )}
      {dialog && (
        <CardDialog
          key={dialog.creating ? "new-" + dialog.list_id : dialog.id}
          card={dialog}
          lists={board.lists}
          boardId={Number(id)}
          canEdit={canEdit}
          canDelete={canOwn}
          canTick={canEdit || board.role === "commenter"}
          canComment={canEdit || board.role === "commenter"}
          userId={user.id}
          owner={board.role === "owner"}
          boardVersion={board.version}
          tags={board.tags || []}
          fieldDefs={board.fields || []}
          epics={board.epics || []}
          members={board.members || []}
          onClose={() => setDialog(null)}
          onSaved={() => { setDialog(null); load() }}
          onOpenChild={(card) => setDialog(card)}
          onConflict={() => { load() }}
        />
      )}
      {archiveOpen && (
        <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) setArchiveOpen(false) }}>
          <div class="panel" role="dialog" aria-modal="true">
            <div class="panel-h"><h2>{t("card.archived")}</h2><button type="button" class="x" onClick={() => setArchiveOpen(false)}>{t("common.close")}</button></div>
            {(board.archived_cards || []).map((card) => (
              <div class="cardish row-actions" key={card.id}>
                <button type="button" class="ghost" onClick={() => { setArchiveOpen(false); setDialog({ ...card, archived: true }) }}>{card.title}</button>
                {(canEdit || canOwn) && (
                  <button type="button" class="ghost" onClick={async () => {
                    const res = await api("/api/v1/cards/" + card.id + "/archive", { method: "POST", body: { archived: false } })
                    if (res.status === 200) { setArchiveOpen(false); load() }
                  }}>{t("card.restore")}</button>
                )}
              </div>
            ))}
          </div>
        </div>
      )}
      {tagsOpen && <TagsDialog boardId={Number(id)} tags={board.tags || []} onClose={() => setTagsOpen(false)} onChanged={load} />}
      {fieldsOpen && <FieldsDialog boardId={Number(id)} fields={board.fields || []} onClose={() => setFieldsOpen(false)} onChanged={load} />}
      {invite && <Invite boardId={Number(id)} onClose={() => setInvite(false)} onSaved={() => { setInvite(false); load() }} />}
      {renameBoard && canOwn && (
        <RenameBoardDialog
          title={board.title}
          onClose={() => setRenameBoard(false)}
          onSave={async (title) => {
            const res = await api("/api/v1/boards/" + id, { method: "PATCH", body: { title } })
            if (res.status === 200) { setRenameBoard(false); load() }
            return res.status === 200
          }}
        />
      )}
    </main>
  )
}

function CardView({ card, canEdit, timeZone, onPointerDown, onOpen }) {
  const state = dueState(card.due_on, card.done, timeZone)
  const cls = "card" + (state === "over" ? " hl-over" : state === "soon" ? " hl-soon" : "")
  function openFromKey(e) {
    if (e.key !== "Enter" && e.key !== " ") return
    e.preventDefault()
    onOpen(card)
  }
  return (
    <article class={cls} data-card={card.id} tabIndex={0} role="button" aria-label={card.title} onKeyDown={openFromKey} onClick={() => { if (!canEdit) onOpen(card) }} onPointerDown={(e) => { if (canEdit) onPointerDown(e, card) }}>
      <h3>
        {card.done && <span class="done-mark" aria-hidden="true">✓</span>}
        <span>{card.title}</span>
      </h3>
      <TagPills tags={card.tags} />
      <AssigneeAvatars people={card.assignees} />
      {card.is_epic && <span class="epic-mark">{t("epic.mark")} {card.child_total ? t("epic.count").replace("{done}", String(card.child_done || 0)).replace("{total}", String(card.child_total)) : ""}</span>}
      <ChecklistCount lists={card.checklists} />
      {(card.due_on || state === "over") && (
        <footer>
          {card.due_on && <span class={"due" + (card.done ? "" : " " + (state || "later"))}>{dueLabel(card.due_on, timeZone)}</span>}
          {state === "over" && <span class="flag">{t("card.overdue")}</span>}
        </footer>
      )}
    </article>
  )
}

function CardDialog({ card, lists, boardId, canEdit, canDelete, canTick, canComment, userId, owner, boardVersion, tags, fieldDefs, epics, members, onClose, onSaved, onOpenChild, onConflict }) {
  const ref = useRef(null)
  const cardMenuRef = useRef(null)
  const previewGen = useRef(0)
  const [title, setTitle] = useState(card.title || "")
  const [body, setBody] = useState(card.body_md || "")
  const [done, setDone] = useState(!!card.done)
  const [due, setDue] = useState(card.due_on || "")
  const [listId, setListId] = useState(card.list_id)
  const [version, setVersion] = useState(card.version)
  const [mode, setMode] = useState("write")
  const [help, setHelp] = useState(false)
  const [preview, setPreview] = useState(card.body_html || "")
  const [error, setError] = useState("")
  const [saving, setSaving] = useState(false)
  const [tagIDs, setTagIDs] = useState((card.tags || []).map((tag) => tag.id))
  const [isEpic, setIsEpic] = useState(!!card.is_epic)
  const [parentId, setParentId] = useState(card.parent_id || "")
  const [fieldVals, setFieldVals] = useState(valuesFrom(card.fields))
  const [cardMenu, setCardMenu] = useState(false)
  const [assigneeIDs, setAssigneeIDs] = useState((card.assignees || []).map((person) => person.user_id))
  const liveTagIDs = (tags || []).map((tag) => tag.id)
  const liveMemberIDs = (members || []).map((person) => person.user_id)
  useDismiss(cardMenu, cardMenuRef, () => setCardMenu(false))
  useEffect(() => {
    const live = new Set(liveTagIDs)
    setTagIDs((list) => list.filter((id) => live.has(id)))
  }, [liveTagIDs.join(",")])
  useEffect(() => {
    const live = new Set(liveMemberIDs)
    setAssigneeIDs((list) => list.filter((id) => live.has(id)))
  }, [liveMemberIDs.join(",")])

  useEffect(() => {
    const root = ref.current
    const previous = document.activeElement
    const items = () => [...root.querySelectorAll("button,input,select,textarea")].filter((el) => !el.disabled)
    items()[0]?.focus()
    function onKey(e) {
      if (e.key === "Escape") { onClose(); return }
      if (e.key !== "Tab") return
      const list = items()
      if (!list.length) return
      const first = list[0]
      const last = list[list.length - 1]
      if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus() }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus() }
    }
    document.addEventListener("keydown", onKey)
    return () => { document.removeEventListener("keydown", onKey); previous?.focus?.() }
  }, [])

  useEffect(() => {
    if (mode !== "preview") return
    const gen = ++previewGen.current
    const timer = setTimeout(async () => {
      const res = await api("/api/v1/preview/markdown", { method: "POST", body: { source: body, board_id: boardId }, quiet: true })
      if (gen !== previewGen.current || res.status !== 200) return
      setPreview(res.data.html || "")
    }, 250)
    return () => clearTimeout(timer)
  }, [body, mode, boardId])

  async function save(e) {
    e.preventDefault()
    if (saving) return
    setSaving(true)
    setError("")
    const live = new Set((tags || []).map((tag) => tag.id))
    const chosen = tagIDs.filter((id) => live.has(id))
    const fields = (fieldDefs || []).map((def) => ({ field_id: def.id, value: fieldValue(def, fieldVals[def.id]) }))
    const parent = isEpic ? null : (parentId ? Number(parentId) : null)
    try {
      if (card.creating) {
        const res = await api("/api/v1/boards/" + boardId + "/cards", {
          method: "POST",
          body: { list_id: listId, title, body_md: body, done, due_on: due, tag_ids: chosen, assignee_ids: assigneeIDs, is_epic: isEpic, parent_id: parent, fields },
        })
        if (res.status === 201) onSaved()
        else setError(t("error.validation"))
        return
      }
      const res = await api("/api/v1/cards/" + card.id, {
        method: "PATCH",
        body: { title, body_md: body, done, due_on: due || null, version, tag_ids: chosen, assignee_ids: assigneeIDs, is_epic: isEpic, parent_id: parent, fields },
      })
      if (res.status === 409) { onConflict(); onClose(); return }
      if (res.status !== 200) { setError(t("error.validation")); return }
      setVersion(res.data.version)
      if (listId !== card.list_id) {
        const moved = await api("/api/v1/cards/" + card.id + "/move", {
          method: "POST",
          body: { list_id: listId, version: res.data.version },
        })
        if (moved.status === 409) { onConflict(); onClose(); return }
        if (moved.status !== 200) { setError(t("error.generic")); return }
      }
      onSaved()
    } finally {
      setSaving(false)
    }
  }

  async function archiveCard() {
    if (saving) return
    setSaving(true)
    const res = await api("/api/v1/cards/" + card.id + "/archive", { method: "POST", body: { archived: !card.archived } })
    setSaving(false)
    if (res.status === 200) onSaved()
  }

  async function deleteCard() {
    if (saving || !window.confirm(t("card.deleteConfirm"))) return
    setSaving(true)
    const res = await api("/api/v1/cards/" + card.id, { method: "DELETE" })
    setSaving(false)
    if (res.status === 204) onSaved()
  }

  return (
    <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <form class="panel" role="dialog" aria-modal="true" aria-labelledby="card-title" ref={ref} onSubmit={save}>
        <div class="panel-h">
          <input id="card-title" class="title-input" value={title} disabled={!canEdit} aria-label={t("card.title")} onInput={(e) => setTitle(e.currentTarget.value)} />
          {!card.creating && (canEdit || canDelete) && (
            <span class="menu-anchor" ref={cardMenuRef}>
              <button type="button" class="icon" aria-label={t("card.menu")} aria-expanded={cardMenu} onClick={() => setCardMenu((v) => !v)}>⋯</button>
              {cardMenu && (
                <div class="colmenu">
                  {(canEdit || canDelete) && (
                    <button type="button" disabled={saving} onClick={() => { setCardMenu(false); archiveCard() }}>{card.archived ? t("card.restore") : t("card.archive")}</button>
                  )}
                  {canDelete && (
                    <button type="button" disabled={saving} onClick={() => { setCardMenu(false); deleteCard() }}>{t("card.delete")}</button>
                  )}
                </div>
              )}
            </span>
          )}
          <button type="button" class="x" aria-label={t("card.close")} onClick={onClose}>×</button>
        </div>
        {(tags.length > 0 || (card.tags || []).length > 0) && (
          <div class="tags" aria-label={t("card.tags")}>
            {(canEdit ? tags : (card.tags || [])).map((tag) => canEdit ? (
              <button type="button" class="pill" key={tag.id} style={{ "--pill": tag.color }} aria-pressed={tagIDs.includes(tag.id)} onClick={() => setTagIDs((list) => list.includes(tag.id) ? list.filter((id) => id !== tag.id) : [...list, tag.id])}>{tag.name}</button>
            ) : (
              <span class="pill" key={tag.id} style={{ background: tag.color }}>{tag.name}</span>
            ))}
          </div>
        )}
        {(members || []).length > 0 && (
          <div class="tags" aria-label={t("card.assignees")}>
            {(canEdit ? members : (card.assignees || [])).map((person) => canEdit ? (
              <button type="button" class="pill person" key={person.user_id} style={{ "--pill": COLORS[person.user_id % COLORS.length] }} aria-pressed={assigneeIDs.includes(person.user_id)} onClick={() => setAssigneeIDs((list) => list.includes(person.user_id) ? list.filter((id) => id !== person.user_id) : [...list, person.user_id])}>{person.display_name || person.username}</button>
            ) : (
              <span class="pill person" key={person.user_id}>{person.display_name || person.username}</span>
            ))}
          </div>
        )}
        <div class="moves">
          <label>{t("card.move")}<select value={listId} disabled={!canEdit} onChange={(e) => setListId(Number(e.currentTarget.value))}>{lists.map((list) => <option value={list.id} key={list.id}>{list.title}</option>)}</select></label>
          <label>{t("card.due")}<input type="date" value={due} disabled={!canEdit} onInput={(e) => setDue(e.currentTarget.value)} /></label>
          <label class="check"><input type="checkbox" checked={done} disabled={!canEdit} onChange={(e) => setDone(e.currentTarget.checked)} /> {t("card.done")}</label>
          {canEdit && !parentId && (
            <label class="check"><input type="checkbox" checked={isEpic} onChange={(e) => { setIsEpic(e.currentTarget.checked); if (e.currentTarget.checked) setParentId("") }} /> {t("epic.mark")}</label>
          )}
          {canEdit && !isEpic && (epics || []).filter((epic) => epic.id !== card.id).length > 0 && (
            <label>{t("epic.parent")}
              <select value={parentId} onChange={(e) => setParentId(e.currentTarget.value)}>
                <option value="">{t("epic.none")}</option>
                {(epics || []).filter((epic) => epic.id !== card.id).map((epic) => (
                  <option value={epic.id} key={epic.id}>{epic.title}{epic.board_id !== boardId ? " · " + epic.board_title : ""}</option>
                ))}
              </select>
            </label>
          )}
        </div>
        {(fieldDefs || []).length > 0 && (
          <div class="card-fields">
            {(fieldDefs || []).map((def) => (
              <FieldInput key={def.id} def={def} value={fieldVals[def.id]} disabled={!canEdit} onChange={(value) => setFieldVals((cur) => ({ ...cur, [def.id]: value }))} />
            ))}
          </div>
        )}
        {isEpic && (card.children || []).length > 0 && (
          <section class="epic-kids" aria-label={t("epic.children")}>
            <h3>{t("epic.children")} ({t("epic.count").replace("{done}", String(card.child_done || 0)).replace("{total}", String(card.child_total || 0))})</h3>
            {(card.children || []).map((kid) => (
              <button type="button" class="ghost" key={kid.id} onClick={() => {
                const found = lists.flatMap((list) => list.cards || []).find((item) => item.id === kid.id)
                if (found) onOpenChild(found)
              }}>{kid.done ? "✓ " : ""}{kid.title}</button>
            ))}
          </section>
        )}
        <div class="md-bar">
          <h3>{t("card.description")}</h3>
          <span class="grow" />
          <button type="button" class="icon" aria-label={t("card.tips")} onClick={() => setHelp((v) => !v)}>?</button>
          <div class="seg">
            <button type="button" aria-pressed={mode === "write"} onClick={() => setMode("write")}>{t("card.write")}</button>
            <button type="button" aria-pressed={mode === "preview"} onClick={() => setMode("preview")}>{t("card.preview")}</button>
          </div>
        </div>
        {help && (
          <p class="cheat">
            <code>**{t("md.bold")}**</code> · <code>*{t("md.italic")}*</code> · <code>~~{t("md.strike")}~~</code> · <code>`{t("md.code")}`</code><br />
            <code>```</code> · {t("md.fence")} · {t("md.table")} · <code>- [ ]</code> · {t("md.task")} · https:// · <code>@{t("md.mention")}</code>
          </p>
        )}
        {mode === "write"
          ? <textarea class="md" value={body} disabled={!canEdit} onInput={(e) => setBody(e.currentTarget.value)} />
          : <div class="md-preview" dangerouslySetInnerHTML={{ __html: preview || "—" }} />}
        {!card.creating && (
          <Checklists cardId={card.id} initial={card.checklists || []} canEdit={canEdit} canTick={canTick} onChanged={onConflict} />
        )}
        {!card.creating && (
          <Comments cardId={card.id} canComment={canComment} userId={userId} owner={owner} version={boardVersion} />
        )}
        {error && <p class="error">{error}</p>}
        {canEdit && (
          <div class="dialog-actions">
            <span class="grow" />
            <button type="button" class="ghost" onClick={onClose}>{t("common.cancel")}</button>
            <button class="primary" type="submit" disabled={saving}>{t("card.save")}</button>
          </div>
        )}
      </form>
    </div>
  )
}

function Invite({ boardId, onClose, onSaved }) {
  const [username, setUsername] = useState("")
  const [role, setRole] = useState("editor")
  const [error, setError] = useState("")
  const [busy, setBusy] = useState(false)
  async function submit(e) {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    const res = await api("/api/v1/boards/" + boardId + "/members", { method: "POST", body: { username, role } })
    setBusy(false)
    if (res.status === 201) onSaved()
    else if (res.status === 404) setError(t("error.forbidden"))
    else setError(t("error.validation"))
  }
  return (
    <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <form class="panel invite" onSubmit={submit}>
        <h2>{t("board.addMember")}</h2>
        <label class="field"><span>{t("users.username")}</span><input value={username} onInput={(e) => setUsername(e.currentTarget.value)} /></label>
        <label class="field"><span>{t("members.role")}</span>
          <select value={role} onChange={(e) => setRole(e.currentTarget.value)}>
            <option value="owner">owner</option>
            <option value="editor">editor</option>
            <option value="commenter">commenter</option>
            <option value="viewer">viewer</option>
          </select>
        </label>
        {error && <p class="error">{error}</p>}
        <div class="dialog-actions">
          <button type="button" class="ghost" onClick={onClose}>{t("common.cancel")}</button>
          <button class="primary" type="submit" disabled={busy}>{t("common.save")}</button>
        </div>
      </form>
    </div>
  )
}

function RenameBoardDialog({ title, onClose, onSave }) {
  const [name, setName] = useState(title)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const field = useRef(null)
  useEffect(() => {
    field.current?.focus()
    function onKey(e) { if (e.key === "Escape") onClose() }
    document.addEventListener("keydown", onKey)
    return () => document.removeEventListener("keydown", onKey)
  }, [onClose])
  async function submit(e) {
    e.preventDefault()
    if (busy) return
    const next = name.trim()
    if (!next) return
    setBusy(true)
    setError("")
    const ok = await onSave(next)
    setBusy(false)
    if (!ok) setError(t("error.validation"))
  }
  return (
    <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <form class="panel" role="dialog" aria-modal="true" aria-labelledby="board-rename-title" onSubmit={submit}>
        <h2 id="board-rename-title">{t("board.rename")}</h2>
        <label class="field"><span>{t("boards.name")}</span>
          <input ref={field} value={name} autoFocus onInput={(e) => setName(e.currentTarget.value)} />
        </label>
        {error && <p class="error">{error}</p>}
        <div class="dialog-actions">
          <button type="button" class="ghost" onClick={onClose}>{t("common.cancel")}</button>
          <button class="primary" type="submit" disabled={busy}>{t("common.save")}</button>
        </div>
      </form>
    </div>
  )
}

export function AddColumnDialog({ onClose, onCreate }) {
  const [title, setTitle] = useState("")
  const [busy, setBusy] = useState(false)
  const field = useRef(null)
  useEffect(() => {
    field.current?.focus()
    function onKey(e) { if (e.key === "Escape") onClose() }
    document.addEventListener("keydown", onKey)
    return () => document.removeEventListener("keydown", onKey)
  }, [onClose])
  async function submit(e) {
    e.preventDefault()
    if (busy) return
    const name = title.trim()
    if (!name) return
    setBusy(true)
    await onCreate(name)
    setBusy(false)
  }
  return (
    <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <form class="panel" role="dialog" aria-modal="true" aria-labelledby="column-title" onSubmit={submit}>
        <h2 id="column-title">{t("board.addColumn")}</h2>
        <label class="field"><span>{t("column.name")}</span>
          <input ref={field} value={title} autoFocus aria-label={t("column.name")} onInput={(e) => setTitle(e.currentTarget.value)} />
        </label>
        <div class="dialog-actions">
          <button type="button" class="ghost" onClick={onClose}>{t("common.cancel")}</button>
          <button class="primary" type="submit" disabled={busy}>{t("board.addColumn")}</button>
        </div>
      </form>
    </div>
  )
}

function ChecklistCount({ lists }) {
  let done = 0
  let total = 0
  for (const list of lists || []) {
    for (const item of list.items || []) {
      total++
      if (item.done) done++
    }
  }
  if (!total) return null
  return <span class="check-count">{done}/{total}</span>
}

function Checklists({ cardId, initial, canEdit, canTick, onChanged }) {
  const [lists, setLists] = useState(initial)
  const [title, setTitle] = useState("")
  const [addingList, setAddingList] = useState(false)
  const [addingItem, setAddingItem] = useState(null)
  const [itemTitle, setItemTitle] = useState({})
  const [busy, setBusy] = useState("")
  const listField = useRef(null)
  const itemField = useRef(null)
  useEffect(() => { if (addingList) listField.current?.focus() }, [addingList])
  useEffect(() => { if (addingItem != null) itemField.current?.focus() }, [addingItem])
  function refresh(next) {
    setLists(next)
    onChanged()
  }
  async function addList(e) {
    e.preventDefault()
    if (busy || !title.trim()) return
    setBusy("list")
    const res = await api("/api/v1/cards/" + cardId + "/checklists", { method: "POST", body: { title } })
    setBusy("")
    if (res.status === 201) {
      setTitle("")
      setAddingList(false)
      refresh([...lists, res.data])
    }
  }
  async function rename(list, next) {
    const name = next.trim()
    if (!name || name === list.title || busy) return
    setBusy("rename-" + list.id)
    const res = await api("/api/v1/checklists/" + list.id, { method: "PATCH", body: { title: name } })
    setBusy("")
    if (res.status === 200) refresh(lists.map((item) => item.id === list.id ? { ...item, title: res.data.title } : item))
  }
  async function removeList(list) {
    if (busy || !window.confirm(t("checklist.deleteConfirm"))) return
    setBusy("delete-" + list.id)
    const res = await api("/api/v1/checklists/" + list.id, { method: "DELETE" })
    setBusy("")
    if (res.status === 204) refresh(lists.filter((item) => item.id !== list.id))
  }
  async function addItem(list, e) {
    e.preventDefault()
    const name = (itemTitle[list.id] || "").trim()
    if (busy || !name) return
    setBusy("item-" + list.id)
    const res = await api("/api/v1/checklists/" + list.id + "/items", { method: "POST", body: { title: name } })
    setBusy("")
    if (res.status === 201) {
      setItemTitle({ ...itemTitle, [list.id]: "" })
      setAddingItem(null)
      refresh(lists.map((item) => item.id === list.id ? { ...item, items: [...(item.items || []), res.data] } : item))
    }
  }
  async function tick(list, item, done) {
    if (busy) return
    setBusy("tick-" + item.id)
    const res = await api("/api/v1/checklist-items/" + item.id, { method: "PATCH", body: { done } })
    setBusy("")
    if (res.status === 200) {
      refresh(lists.map((entry) => entry.id === list.id ? { ...entry, items: entry.items.map((line) => line.id === item.id ? { ...line, done: res.data.done } : line) } : entry))
    }
  }
  async function removeItem(list, item) {
    if (busy) return
    setBusy("drop-" + item.id)
    const res = await api("/api/v1/checklist-items/" + item.id, { method: "DELETE" })
    setBusy("")
    if (res.status === 204) refresh(lists.map((entry) => entry.id === list.id ? { ...entry, items: entry.items.filter((line) => line.id !== item.id) } : entry))
  }
  return (
    <section class="checks" aria-label={t("checklist.title")}>
      {lists.length > 0 && <h3>{t("checklist.title")}</h3>}
      {lists.map((list) => (
        <div class="check-list" key={list.id}>
          {canEdit
            ? <input class="rename-input" defaultValue={list.title} aria-label={t("checklist.name")} disabled={busy === "rename-" + list.id} onBlur={(e) => rename(list, e.currentTarget.value)} onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); e.currentTarget.blur() } }} />
            : <h3>{list.title}</h3>}
          {(list.items || []).map((item) => (
            <div class="check-item" key={item.id}>
              <label class="check">
                <input type="checkbox" checked={!!item.done} disabled={!canTick || busy === "tick-" + item.id} onChange={(e) => tick(list, item, e.currentTarget.checked)} />
                <span>{item.title}</span>
              </label>
              {canEdit && (
                <button type="button" class="trash" disabled={busy === "drop-" + item.id} aria-label={t("checklist.deleteItem")} title={t("checklist.deleteItem")} onClick={() => removeItem(list, item)}>
                  <TrashIcon />
                </button>
              )}
            </div>
          ))}
          {canEdit && addingItem === list.id && (
            <div class="check-add">
              <input ref={itemField} value={itemTitle[list.id] || ""} aria-label={t("checklist.item")} placeholder={t("checklist.item")} onInput={(e) => setItemTitle({ ...itemTitle, [list.id]: e.currentTarget.value })} onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); addItem(list, e) } if (e.key === "Escape") setAddingItem(null) }} />
              <div class="dialog-actions">
                <button type="button" class="ghost" onClick={() => setAddingItem(null)}>{t("common.cancel")}</button>
                <button type="button" class="ghost" disabled={busy === "item-" + list.id} onClick={(e) => addItem(list, e)}>{t("common.save")}</button>
              </div>
            </div>
          )}
          {canEdit && addingItem !== list.id && (
            <button type="button" class="ghost" onClick={() => setAddingItem(list.id)}>{t("checklist.addItem")}</button>
          )}
          {canEdit && <button type="button" class="ghost" disabled={busy === "delete-" + list.id} onClick={() => removeList(list)}>{t("checklist.delete")}</button>}
        </div>
      ))}
      {canEdit && addingList && (
        <div class="check-add">
          <input ref={listField} value={title} aria-label={t("checklist.name")} placeholder={t("checklist.name")} onInput={(e) => setTitle(e.currentTarget.value)} onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); e.stopPropagation(); addList(e) } if (e.key === "Escape") setAddingList(false) }} />
          <div class="dialog-actions">
            <button type="button" class="ghost" onClick={() => setAddingList(false)}>{t("common.cancel")}</button>
            <button type="button" class="ghost" disabled={busy === "list"} onClick={(e) => addList(e)}>{t("common.save")}</button>
          </div>
        </div>
      )}
      {canEdit && !addingList && (
        <button type="button" class="ghost" onClick={() => setAddingList(true)}>{t("checklist.add")}</button>
      )}
    </section>
  )
}

function commentTime(iso) {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ""
  return new Intl.DateTimeFormat(lang(), { dateStyle: "medium", timeStyle: "short" }).format(date)
}

function Comments({ cardId, canComment, userId, owner, version }) {
  const [comments, setComments] = useState([])
  const [ready, setReady] = useState(false)
  const [body, setBody] = useState("")
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState(null)
  const [draft, setDraft] = useState("")
  const [busy, setBusy] = useState("")
  const addField = useRef(null)
  function load() {
    api("/api/v1/cards/" + cardId + "/comments").then((res) => {
      if (res.status === 200) setComments(res.data.comments || [])
      setReady(true)
    })
  }
  useEffect(load, [cardId, version])
  useEffect(() => {
    if (!canComment) { setEditing(null); setAdding(false) }
  }, [canComment])
  useEffect(() => { if (adding) addField.current?.focus() }, [adding])
  async function add() {
    if (busy || !body.trim()) return
    setBusy("add")
    const res = await api("/api/v1/cards/" + cardId + "/comments", { method: "POST", body: { body } })
    setBusy("")
    if (res.status === 201) { setBody(""); setAdding(false); load() }
  }
  async function save(comment) {
    if (busy || !draft.trim()) return
    setBusy("edit-" + comment.id)
    const res = await api("/api/v1/comments/" + comment.id, { method: "PATCH", body: { body: draft } })
    setBusy("")
    if (res.status === 200) { setEditing(null); load() }
  }
  async function remove(comment) {
    if (busy || !window.confirm(t("comment.deleteConfirm"))) return
    setBusy("delete-" + comment.id)
    const res = await api("/api/v1/comments/" + comment.id, { method: "DELETE" })
    setBusy("")
    if (res.status === 204) load()
  }
  return (
    <section class="comments" aria-label={t("comment.title")}>
      <h3>{t("comment.title")}</h3>
      {canComment && adding && (
        <div class="comment-add">
          <textarea ref={addField} class="md" value={body} aria-label={t("comment.add")} onInput={(e) => setBody(e.currentTarget.value)} onKeyDown={(e) => { if (e.key === "Escape") { setAdding(false); setBody("") } }} />
          <div class="dialog-actions">
            <button type="button" class="ghost" onClick={() => { setAdding(false); setBody("") }}>{t("common.cancel")}</button>
            <button type="button" class="ghost" disabled={busy === "add"} onClick={add}>{t("comment.add")}</button>
          </div>
        </div>
      )}
      {canComment && !adding && (
        <button type="button" class="ghost" onClick={() => setAdding(true)}>{t("comment.add")}</button>
      )}
      {!ready && <Spinner />}
      {ready && comments.length === 0 && <p class="note">{t("comment.empty")}</p>}
      {comments.map((comment) => (
        <article class="comment" key={comment.id}>
          <header>
            <b>{comment.display_name || comment.username}</b>
            <time dateTime={comment.created_at}>{commentTime(comment.created_at)}</time>
            <span class="grow" />
            <span class="comment-tools">
              {canComment && comment.user_id === userId && editing !== comment.id && (
                <button type="button" class="ghost" onClick={() => { setEditing(comment.id); setDraft(comment.body) }}>{t("comment.edit")}</button>
              )}
              {canComment && editing === comment.id && (
                <span class="dialog-actions">
                  <button type="button" class="ghost" onClick={() => setEditing(null)}>{t("common.cancel")}</button>
                  <button type="button" class="ghost" disabled={busy === "edit-" + comment.id} onClick={() => save(comment)}>{t("comment.save")}</button>
                </span>
              )}
              {(comment.user_id === userId || owner) && (
                <button type="button" class="ghost" disabled={busy === "delete-" + comment.id} onClick={() => remove(comment)}>{t("comment.delete")}</button>
              )}
            </span>
          </header>
          {canComment && editing === comment.id
            ? <textarea value={draft} aria-label={t("comment.edit")} onInput={(e) => setDraft(e.currentTarget.value)} />
            : <div class="md-preview" dangerouslySetInnerHTML={{ __html: comment.body_html || "" }} />}
        </article>
      ))}
    </section>
  )
}

function TagPills({ tags }) {
  if (!tags || !tags.length) return null
  return (
    <div class="tags">
      {tags.map((tag) => <span class="pill" key={tag.id} style={{ background: tag.color }}>{tag.name}</span>)}
    </div>
  )
}

function initial(person) {
  return (person.display_name || person.username || "?").trim().slice(0, 1).toUpperCase()
}

function AssigneeAvatars({ people }) {
  if (!people || !people.length) return null
  return (
    <div class="who card-who">
      {people.map((person) => (
        <span class="av" key={person.user_id} title={person.display_name || person.username} style={{ background: COLORS[person.user_id % COLORS.length] }}>
          {initial(person)}
        </span>
      ))}
    </div>
  )
}

function TagsDialog({ boardId, tags, onClose, onChanged }) {
  const [name, setName] = useState("")
  const [color, setColor] = useState(TAG_COLORS[0])
  const [adding, setAdding] = useState(false)
  const [busy, setBusy] = useState("")
  const nameField = useRef(null)
  useEffect(() => { if (adding) nameField.current?.focus() }, [adding])
  async function create(e) {
    e.preventDefault()
    if (busy) return
    setBusy("create")
    const res = await api("/api/v1/boards/" + boardId + "/tags", { method: "POST", body: { name, color } })
    setBusy("")
    if (res.status === 201) { setName(""); setAdding(false); onChanged() }
  }
  async function remove(tag) {
    if (busy || !window.confirm(t("tags.deleteConfirm"))) return
    setBusy("delete-" + tag.id)
    const res = await api("/api/v1/tags/" + tag.id, { method: "DELETE" })
    setBusy("")
    if (res.status === 204) onChanged()
  }
  return (
    <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <div class="panel" role="dialog" aria-modal="true" aria-labelledby="tags-title">
        <div class="panel-h">
          <h2 id="tags-title">{t("tags.title")}</h2>
          <button type="button" class="x" aria-label={t("common.close")} onClick={onClose}>×</button>
        </div>
        {tags.length === 0 && <p class="note">{t("tags.empty")}</p>}
        {tags.map((tag) => (
          <TagRow key={tag.id} tag={tag} busy={busy} onSave={async (next) => {
            const patch = {}
            if (next.name !== tag.name) patch.name = next.name
            if (next.color !== tag.color) patch.color = next.color
            if (!Object.keys(patch).length) return
            setBusy("save-" + tag.id)
            const res = await api("/api/v1/tags/" + tag.id, { method: "PATCH", body: patch })
            setBusy("")
            if (res.status === 200) onChanged()
          }} onRemove={() => remove(tag)} />
        ))}
        {adding
          ? (
            <form class="sec" onSubmit={create}>
              <label class="field"><span>{t("tags.name")}</span><input ref={nameField} value={name} onInput={(e) => setName(e.currentTarget.value)} /></label>
              <div class="swatches" role="group" aria-label={t("tags.color")}>
                {TAG_COLORS.map((swatch) => (
                  <button type="button" class="swatch" key={swatch} style={{ background: swatch }} aria-label={swatch} aria-pressed={color === swatch} onClick={() => setColor(swatch)} />
                ))}
              </div>
              <div class="dialog-actions">
                <button type="button" class="ghost" onClick={() => setAdding(false)}>{t("common.cancel")}</button>
                <button class="primary" type="submit" disabled={busy === "create"}>{t("tags.add")}</button>
              </div>
            </form>
          )
          : <button type="button" class="ghost sec" onClick={() => setAdding(true)}>{t("tags.add")}</button>}
      </div>
    </div>
  )
}

function TagRow({ tag, busy, onSave, onRemove }) {
  const [name, setName] = useState(tag.name)
  const [color, setColor] = useState(tag.color)
  const dirty = name.trim() !== tag.name || color !== tag.color
  return (
    <div class="tag-row cardish">
      <span class="pill" style={{ background: color }}>{name || tag.name}</span>
      <input value={name} aria-label={t("tags.name")} disabled={busy === "save-" + tag.id} onInput={(e) => setName(e.currentTarget.value)} />
      <div class="swatches" role="group" aria-label={t("tags.color")}>
        {TAG_COLORS.map((swatch) => (
          <button type="button" class="swatch" key={swatch} style={{ background: swatch }} aria-label={swatch} aria-pressed={color === swatch} onClick={() => setColor(swatch)} />
        ))}
      </div>
      <div class="dialog-actions">
        {dirty && <button type="button" class="primary" disabled={busy === "save-" + tag.id} onClick={() => onSave({ name: name.trim(), color })}>{t("common.save")}</button>}
        <button type="button" class="trash" disabled={busy === "delete-" + tag.id} aria-label={t("tags.delete")} title={t("tags.delete")} onClick={onRemove}><TrashIcon /></button>
      </div>
    </div>
  )
}

function FieldsDialog({ boardId, fields, onClose, onChanged }) {
  const [adding, setAdding] = useState(false)
  const [name, setName] = useState("")
  const [kind, setKind] = useState("text")
  const [options, setOptions] = useState("")
  const [busy, setBusy] = useState("")
  const nameField = useRef(null)
  useEffect(() => { if (adding) nameField.current?.focus() }, [adding])
  async function create(e) {
    e.preventDefault()
    if (busy) return
    setBusy("create")
    const body = { name, kind }
    if (kind === "select") body.options = options.split("\n").map((line) => line.trim()).filter(Boolean)
    const res = await api("/api/v1/boards/" + boardId + "/fields", { method: "POST", body })
    setBusy("")
    if (res.status === 201) { setName(""); setOptions(""); setAdding(false); onChanged() }
  }
  async function save(def, next) {
    if (busy) return
    setBusy("save-" + def.id)
    const res = await api("/api/v1/fields/" + def.id, { method: "PATCH", body: next })
    setBusy("")
    if (res.status === 200) onChanged()
  }
  async function remove(def) {
    if (busy || !window.confirm(t("fields.deleteConfirm"))) return
    setBusy("delete-" + def.id)
    const res = await api("/api/v1/fields/" + def.id, { method: "DELETE" })
    setBusy("")
    if (res.status === 204) onChanged()
  }
  return (
    <div class="backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <div class="panel" role="dialog" aria-modal="true" aria-labelledby="fields-title">
        <div class="panel-h">
          <h2 id="fields-title">{t("fields.title")}</h2>
          <button type="button" class="x" aria-label={t("common.close")} onClick={onClose}>×</button>
        </div>
        {fields.length === 0 && <p class="note">{t("fields.empty")}</p>}
        {fields.map((def) => (
          <FieldRow key={def.id} def={def} busy={busy} onSave={(next) => save(def, next)} onRemove={() => remove(def)} />
        ))}
        {adding
          ? (
            <form class="sec" onSubmit={create}>
              <label class="field"><span>{t("fields.name")}</span><input ref={nameField} value={name} onInput={(e) => setName(e.currentTarget.value)} /></label>
              <label class="field"><span>{t("fields.kind")}</span>
                <select value={kind} onChange={(e) => setKind(e.currentTarget.value)}>
                  {["text", "number", "date", "checkbox", "select"].map((id) => <option value={id} key={id}>{t("fields.kind." + id)}</option>)}
                </select>
              </label>
              {kind === "select" && (
                <label class="field"><span>{t("fields.optionsHint")}</span>
                  <textarea value={options} onInput={(e) => setOptions(e.currentTarget.value)} />
                </label>
              )}
              <div class="dialog-actions">
                <button type="button" class="ghost" onClick={() => setAdding(false)}>{t("common.cancel")}</button>
                <button class="primary" type="submit" disabled={busy === "create"}>{t("fields.add")}</button>
              </div>
            </form>
          )
          : <button type="button" class="ghost sec" onClick={() => setAdding(true)}>{t("fields.add")}</button>}
      </div>
    </div>
  )
}

function FieldRow({ def, busy, onSave, onRemove }) {
  const [name, setName] = useState(def.name)
  const [options, setOptions] = useState((def.options || []).join("\n"))
  const dirty = name.trim() !== def.name || (def.kind === "select" && options !== (def.options || []).join("\n"))
  return (
    <div class="tag-row cardish">
      <b>{t("fields.kind." + def.kind)}</b>
      <input value={name} aria-label={t("fields.name")} onInput={(e) => setName(e.currentTarget.value)} />
      {def.kind === "select" && (
        <textarea value={options} aria-label={t("fields.options")} onInput={(e) => setOptions(e.currentTarget.value)} />
      )}
      <div class="dialog-actions">
        {dirty && <button type="button" class="primary" disabled={busy === "save-" + def.id} onClick={() => {
          const next = { name: name.trim() }
          if (def.kind === "select") next.options = options.split("\n").map((line) => line.trim()).filter(Boolean)
          onSave(next)
        }}>{t("common.save")}</button>}
        <button type="button" class="trash" disabled={busy === "delete-" + def.id} aria-label={t("fields.delete")} title={t("fields.delete")} onClick={onRemove}><TrashIcon /></button>
      </div>
    </div>
  )
}

function FieldInput({ def, value, disabled, onChange }) {
  if (def.kind === "checkbox") {
    return (
      <label class="check">
        <input type="checkbox" checked={!!value} disabled={disabled} onChange={(e) => onChange(e.currentTarget.checked)} />
        {def.name}
      </label>
    )
  }
  if (def.kind === "select") {
    return (
      <label class="field"><span>{def.name}</span>
        <select value={value || ""} disabled={disabled} onChange={(e) => onChange(e.currentTarget.value)}>
          <option value=""></option>
          {(def.options || []).map((opt) => <option value={opt} key={opt}>{opt}</option>)}
        </select>
      </label>
    )
  }
  const type = def.kind === "number" ? "number" : def.kind === "date" ? "date" : "text"
  return (
    <label class="field"><span>{def.name}</span>
      <input type={type} value={value ?? ""} disabled={disabled} onInput={(e) => onChange(e.currentTarget.value)} />
    </label>
  )
}

function valuesFrom(fields) {
  const out = {}
  for (const item of fields || []) out[item.field_id] = item.value
  return out
}

function fieldValue(def, value) {
  if (def.kind === "checkbox") return !!value
  if (def.kind === "number") {
    if (value === "" || value == null) return null
    const n = Number(value)
    return Number.isFinite(n) ? n : null
  }
  if (value === "" || value == null) return null
  return value
}

function TrashIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true">
      <path fill="currentColor" d="M6 2h4l.5 1H14v1.5H2V3h3.5L6 2zm1 4v6h1V6H7zm3 0v6h1V6h-1zM5 6v6h1V6H5zM3.5 13.5A1.5 1.5 0 0 0 5 15h6a1.5 1.5 0 0 0 1.5-1.5V5h-9v8.5z" />
    </svg>
  )
}

function typing(target) {
  const tag = target?.tagName
  return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || target?.isContentEditable
}
