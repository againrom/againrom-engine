# A second-game map gets the change report, trigger copy between maps and grouped edits

## Result

An author of a second-game map can now open the change report, which lists what differs from the stored map. The author
can copy a trigger from another second-game map together with the records it names. Several edits, such as a
selection edit, now apply as one undo step. The Mod window already offers its Missions, texts, pages, handouts,
import and diff on a second-game map.

## Authority

- Owner: the card «Аудит паритета редакторов: вторая игра против первой», «делай на неоне»: a map-maker builds a
  second-game map with every tool the first game's editor offers.
- Audit rows 18 and 22 to 23 of `pipeline/reviews/editor-parity-rom2.md`: closed by data in the row.

## Rules

1. When a second-game map is open, the editor offers the change report, trigger copy from a clip and grouped edits.
2. When the stored map is read, its planes and the bytes of each editable record are returned as for the first game.
3. A first-game map keeps every seam it offered.

## Code

| kind | its one builder | change |
|---|---|---|
| editor tool offered per game | `seams` of the second-game row in `pkg/game/mapeditrow.go` | three seams added as data |
| trigger copy between maps | `copyTrigger` in `pkg/game/mapinspectionscriptauthor.go` | the layout check also compares the format |

## Proof

| test | rules |
|---|---|
| `TestSecondEditorOffersChangeReportAndGroupedEdits` | 1, 2 |
| `TestFirstGameEditorRowsKeepTheirContent` (existing) | 3 |

Release tests at the release: none.

## Open debt

- Row 20 (item recipe of the sack window) and row 21 (test-play party window): each waits for a claim; rows 4, 6, 7,
  13 to 17 and 24 also wait for claims (audit file).
- The refusal of a trigger copied from a map of the other game has no test: no mixed-game clip fixture exists.
