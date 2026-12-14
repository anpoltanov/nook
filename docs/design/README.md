# Board design

The product is **nook**. Linen is the baseline. A board is columns of cards. There are no swimlanes.

Open [design-a-linen.html](design-a-linen.html) in a browser. No build step.

The board header has the board name, search, and the signed-in person. Language and theme are in Settings, opened from that avatar. The draft opens in English. Russian is the other language in Settings. Theme is Light, Dark, or Auto. Auto follows the system, including when the system changes, and the choice is remembered. The default time zone in the draft is UTC.

«Заменить лампу в прихожей» is an epic. «Снять старый патрон» and «Отвезти старую лампу в переработку» are ordinary cards in the columns, linked to it. The epic shows 1/2 done.

Cards mix Russian and English. The shell follows Settings. Inter covers Cyrillic, including ё. Russian labels are not tracked small-caps.

**Highlight, default.** Due date only («только срок»). Overdue turns the left edge red and adds a badge. Due today or within two days turns the edge amber. Tags do not color the edge.

**Done cards.** A small green check beside the title. The title stays full strength. The card is not washed and not faded, and the left edge stays free for red and amber. A green hairline on that edge was close, but then the edge means two things. A wash colors the whole done column and competes with those accents. Fading only the tags does not read as done. The comparison page shows all four.

Tags are soft rectangles with a small corner radius, a tinted fill, and darker text in the same hue. In the dark theme the fill is a muted translucent tint. No dot, not a capsule.

Each column has a menu: rename, move left or right, delete. Deleting a column that still has cards asks where those cards should go, then removes the column. “+ Column” adds one at the end. Moving a card does not mark it done. Done is a checkbox on the card.

The description and the comment box have a formatting-tips button and a write / preview toggle. Markdown is CommonMark plus GitHub tables, task lists, fenced code, strikethrough, and autolinks, and `@name` mentions. The app renders that with goldmark and sanitizes with bluemonday.

Import is an admin screen: the export, who maps to whom, a dry-run report, progress, and a summary. The same steps exist as a command.

Drag a card between columns. Click a card for the dialog. `/` focuses search. Esc closes the dialog.

Screenshots:

| | |
| --- | --- |
| Board, light | [desktop](screenshots/design-a-linen-desktop.png) |
| Board, dark | [dark](screenshots/design-a-linen-dark.png) |
| Phone | [phone](screenshots/design-a-linen-mobile.png) |
| Card | [lamp](screenshots/design-a-linen-modal.png) |
| Import | [import](screenshots/design-a-linen-import.png) |
| Profile | [profile](screenshots/design-a-linen-profile.png) |
| Settings | [settings](screenshots/design-a-linen-settings.png) |
| Highlight options | [options](screenshots/design-a-linen-highlights.png) |

## Archive

Paper and Ledger are not part of the build. They were earlier sketches and are not included in this repository.
