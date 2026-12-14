# Documents wrap to the whole page; second-game allies share sight; signposts index their program

## Result

In the first game a document's paragraph opens with as many words as the page holds, its first line
only drawn 14 pixels in. In the second game an ally whose relation gives vision uncovers the fog,
objective rows draw white, red or grey by state, a signpost runs the action at its place in the
compiled list, and the Russian game refuses a map out of reach in the original's English words.

## Authority

- Owner: «Всецело тратимся на» (divergence closure pass 3); «implement in big batches».
- Seat: `DIV-1515` and `DIV-4179` carry no owner direction; the claims rule them.
- Built: `DIV-1387` closed (`TEXT-179` High); `DIV-4182` (`R2-ENGINE-4130` High / Medium); `DIV-4179`
  (`R2-ENGINE-4131` High / Medium, plain reading); `DIV-4557` (`R2-ENGINE-4139` High / Medium, entry 15
  and red first); `DIV-5248` (`R2-ENGINE-4134` High, `R2-ENGINE-4133` High / Medium).
- Ledger only, closed: `DIV-1549` (`TEXT-180` High), `DIV-4620` (`R2-ENGINE-4136` High / Medium).
- Ledger only, open with the run the claim names: `DIV-1546` (`MENU-233`), `DIV-136` (`MENU-234`),
  `DIV-259` and `DIV-1248` (`AI-1307`), `DIV-2783` (`SAV-1669`), `DIV-4288` (`R2-ENGINE-4135`),
  `DIV-5646` (`R2-ENGINE-4137`), `DIV-4556` (`R2-ENGINE-4138`), `DIV-5309` (`R2-ENGINE-4132`, not built),
  `DIV-1515` (`MENU-233`, not built: the engine's own three-card page needs its keyboard paging).
- Per-row detail: `review/story1931-dc-misc-adopt/RESULT.md`.

## Rules

1. Every line of a document, a paragraph's first included, wraps to the page's 456 px.
2. A paragraph's first line is drawn 14 px in and justified to 442 px.
3. In the second game owner Q's bodies uncover viewer P's fog when M[Q][P] has 0x10 or M[P][Q] has 0x08.
4. The viewer's own bodies always uncover; the first game admits no other owner.
5. A second-game objective row draws white for bit 2, red for bit 4, grey for bit 1; none keeps the row above's.
6. Both roots refuse a map outside the level bounds in the English texts.
7. A signpost runs the compiled instant its word indexes; an index past the program runs nothing.

## Code

| kind | its one builder | change |
|---|---|---|
| text wrapper | `pkg/ui/documents.go:207` documentLines, `pkg/ui/linebreak.go:125` lineBox | first-line budget retired |
| documents paint | `pkg/ui/documents.go:226` drawDocumentLine | unchanged: indent and justify |
| fog stamp gate | `pkg/sim/sight.go:452` fogRevealed; SAV `pkg/formats/sav/engine_form.go:650` | relation sight bits |
| game profile | `pkg/sim/gameprofile.go:22` relationSight | second game true |
| script slot runner | `pkg/sim/structureuse.go:250` runSlotAction | Pointer by compiled index |
| objectives window | `pkg/ui/questobjectives.go:164` questPicture, `:75` questRowInks | row ink by mark |
| engine words | `pkg/words/text/ru/strings.toml:180`, `pkg/game/levelbounds.go:96` refuseLevel | RU text is EN |

## Proof

| test | rules |
|---|---|
| `TestDocumentParagraphIndentIsFourteenAndNarrowsTheFirstLineStrictly` (extended) | 1, 2 |
| `TestWrapDocumentParagraphIndentsOnlyTheFirstLineAndNarrowsItsBudget` (rewritten) | 1 |
| `TestLineBreakSurfacesKeepTheirBreaks` (30 document answers re-recorded) | 1 |
| `TestTheFogStampLeavesTheAIReaderAndServesTheSecondGame` (extended) | 3, 4 |
| `TestQuestObjectiveRowsDrawTheirMarks` (extended) | 5 |
| `TestSecondGameEntryRefusesTooWeakAndTooStrong` (extended) | 6 |
| `TestPointerRunsTheInstantCompiledFromItsSlot`, `TestScriptSlotsSurviveTheByteForm` (rewritten) | 7 |

Release tests at the release: `TestReleaseFogStampAfterColdLoad`, `TestReleaseSecondGameMinimapMarks`,
`TestReleaseQuestObjectivesAndMainMenuHall`, `TestReleaseDocumentsPanelComposesTheShippedPictureElement`,
the signpost route witness, and every second-game release test that compares a fog plane, a World hash
or a SAV on a map with sight bits.

## Open debt

- `DIV-1515`: a claim on how the original shows more than three offers, then the keys follow `MENU-233`.
- `DIV-5309`: a Shop page that reports a refused deal to the session.
