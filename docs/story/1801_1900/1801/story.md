# A save keeps the order machine as the state pages read it

## Result

A save made after loading an original first-game save now keeps the whole diplomacy block, row 0 and column 0
included, as the file held it. A second-game mission save now writes a unit that walks on a move order as a unit
under a move order, as the original holds it while the unit walks. The rest of what a save keeps of groups, orders
and relations already matched the state pages; those rows now have tests, and every row without a claim is in the
ledger.

## Authority

- Owner: one order, group and AI machine per game through one builder per kind; every row built or in the ledger.
- Owner SAV ruling: a field is written from the current state, then a rule from evidence, then the loaded bytes.
- `SESS-073`, `SAV-SESS-031`: first game, the diplomacy block is written and read as a whole.
- `R2-ENGINE-541` (High / Medium), `R2-ENGINE-1074` (High / Medium): second game, the setters of order 1, the order read
  after a ground click, and the Move Group of programme 4.
- `R2-ENGINE-823`, `R2-ENGINE-845`, `R2-ENGINE-846` (Medium), `R2-SESSION-339` (High): second game, command and matrix.
- DIV-5383 to DIV-5386 written, DIV-5387 to DIV-5402 unused. DIV-2895, DIV-2897, DIV-4471, DIV-5154 updated.

## Rules

1. First game, High for the saved block: a save after loading an original keeps row 0 and column 0 of the matrix.
2. Second game, Medium: a save writes a walking unit of a Group of programme 4 as order 1, byte 1; other orders stay.
3. Second game, High / Medium: a mission save writes an idle hero under order 0xc and a guard Group's units under 0xb.
4. Second game, High: a mission save writes bit 0x10 on each Player's own matrix cell and 65500 at command word +0x16.
5. Second game, Medium: a mission save writes each member's post, walk goal and attack target key in its command.
6. First game, High / Medium: a loaded Group continues from its saved block, and each member keeps its saved order.

## Code

| kind | its one builder | change |
|---|---|---|
| relation matrix | `pkg/sim/relations.go` Stored | the whole block is written, row 0 and column 0 included |
| second game Unit record | `pkg/formats/sav/engine_form.go` formOrder | only a walking Move Group member under the walk order is written under order 1 |
| second game command block | `pkg/formats/sav/engine_form.go` commandFill | unchanged, matches the claims |
| Group programme words | `pkg/sim/groupwords.go` setGroupWords | unchanged, matches the claims |
| Group continuation | `pkg/sim/savedgroups.go` savedGroupPassTraced | unchanged, matches the claims |

## Proof

| test | rules |
|---|---|
| `TestSaveKeepsTheRelationRowAndColumnZeroOfALoadedMatrix` | 1 |
| `TestStoredKeepsTheSlotZeroRowAndColumnByteForByte` | 1 |
| `TestSecondMissionSaveWritesTheWalkOrder` | 2, 3 |
| `TestTheSecondGameWalkOrderReplacesOnlyTheWalk` | 2 |
| `TestSecondMissionSaveWritesOwnSightAndCommandWord` | 4 |
| `TestSecondMissionGroupWritesItsProgrammeAndPosts` | 5 |
| `TestSecondMissionSaveWritesTheHeroWalkGoal` | 5 |
| `TestSecondMissionSaveWritesTheAttackTarget` | 5 |
| `TestSavedGroupsSuccessorIsMutationSensitive` | 6 |

Release tests at the release: none.

## Open debt

- DIV-5383: the matrix writers of join, leave and row set. DIV-5384: a saved patrol cursor outside its ring.
- DIV-5385: the command selectors +9, +0x15, +0x20, +0x50 and the point list. DIV-5386: the movement block of a record.
- DIV-4471: the Group fields of a mission start. DIV-5154: command word +0xb0 across a save.
- DIV-2895, DIV-2897: the +0x71 byte and a map entry whose owner is not in the roster.
