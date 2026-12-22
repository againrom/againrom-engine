# The map editor's MCP server moves a mod global to a new number with every reference

## Result

An MCP client of the map editor gives a global of the open mod a new number in one call. The Globals page
row, every trigger check and action of every map of the mod that names the global, and every hand-out
whose condition names it take the new number together, as one undo step. A taken number, a number out of
range and a reference whose global cannot be known are refused with nothing changed; a dry call lists
what would move.

## Authority

- Owner, priority: «Вообще поверхность mcp должна быть не менее чем сам редактор и даже гибче, где
  человеку как раз трудно»; «Запускай все в параллель».
- Standing rulings: every edit through the one command table; one builder per kind; focused tests only.
- Story 1875 open debt: renumber refused kind global.

## Rules

1. renumber kind global moves the page row to the new number; its name, start value and notes stay.
2. Every node of every map of the mod whose first slot names the global takes the new number; no other byte changes.
3. The open map changes in the editor; the other maps of the mod change as drafts the next Save writes.
4. Every hand-out whose condition names the global takes the new number.
5. The page row, the open map, the other maps and the hand-outs are one undo step.
6. A number another global holds is refused naming it; a number outside 1..1024 is refused with the range.
7. A global node whose first slot is not a plain number refuses the call naming its map and node.
8. A map that names the global while it is open in another tab refuses the call naming the map.
9. A dry call answers the row, each map with its node count and the hand-outs, and changes nothing.

## Code

| kind | its one builder | change |
|---|---|---|
| typed editor command | `renumber` row `pkg/ui/mapeditorcommandmissions.go:51` | global form in the same entry: `renumberGlobal` `:396` via `modMissionEdit` `pkg/ui/mapeditorcommandwindow.go:709`; host seam `ModGlobalRenumber` `:338` |
| global node decoder | `scriptGlobalUses` `pkg/game/mapcheckglobals.go:81` | its node table is now `globalNodes` `:61`, with `Plain` |
| map script walk of the mod | `globalUsers` `pkg/game/mapeditormodglobals.go:103` | walk extracted as `modMapScripts` `:42`, with each map's model and read error |
| globals page row write | `editGlobals` `pkg/game/mapeditormodglobals.go:195` (`kindFiles.editRows` `pkg/game/mapeditormodterrain.go:537`) | unchanged; the row's id is written as data |
| map script edit | `setFieldOn` `pkg/game/mapinspectionedit.go:889` (the Script panel's value field) | applied to the open map in `change` `:227` and to other maps' models (`moveGlobalNodes` `pkg/game/mapeditormodglobalmove.go:142`) |
| hand-out condition write | `editOffer` `pkg/game/mapeditormodtowns.go:731` | `editOfferGlobal` reads the step's draft, not the held one |
| mod map save, undo | map drafts in the project's files, written by the mod save `SaveIntoMod` `pkg/game/modmapsave.go:235`; one step of `editKind` `pkg/game/mapeditormodterrain.go:457` joined to `change` as `pointMessageParts` `pkg/game/mapmessagepages.go:687` joins | `RenumberModGlobal` `pkg/game/mapeditormodglobalmove.go:31` |
| open map lookup | `openModMap`'s loop `pkg/game/mapeditoropenmaps.go` | extracted as `openMapAt` `:207` |

replace_text's walk reads the open map's texts through the window document; a global's references are
nodes in every map of the mod, which only the Globals page's walk reads, so that walk was extracted and
reused. No second decoder, map walk, page writer or map writer was added.

## Proof

| test | rules |
|---|---|
| `TestRenumberGlobalMovesThePageRowAndTheNodesOfEveryMap` | 1, 2, 3, 5 |
| `TestRenumberGlobalRefusesATakenNumberAndDryChangesNothing` | 6, 9 |
| `TestRenumberGlobalRefusesANodeItCannotRead` | 7 |
| `TestRenumberGlobalRefusesAMapOpenInAnotherTab` | 8 |
| `TestRenumberGlobalMovesTheHandoutCondition` | 4 |

Release tests at the release: none.

## Open debt

- A map open in another tab is refused, not moved: its tab holds its own model and undo history.
- A save made before the call keeps the global's value under the old number.
- Review report: `review/story1880-global-renumber/RESULT.md`.
