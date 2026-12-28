# Find and replace words throughout a mod

## Result

A map maker can search both languages of a mod, including maps that are closed.
A scrolling preview lists the old and new words and files the editor could not read.
Undo on the starting tab restores the group. Saving the mod keeps the latest words.

## Authority

- Owner: «Доделывай mcp». The accepted plan covers all mod text sources in both games.

## Rules

1. Count each stored value once by source and language. Leave keys intact and report excluded scripts and registries.
2. A language filter selects only that language. A report lists selected languages with no hits.
3. Scroll through separate lines for the source, place, old text and new text. Preview leaves files and history intact.
4. List unreadable files and skip them. Explicit source names limit the run to those sources.
5. A value the format cannot store names its place and leaves the group unchanged.
6. Undo from the starting tab restores the group. Other tabs name that tab at the shared step.
7. Save keeps later page edits, even a return to saved words, plus dialogue comments, reply conditions and actions.
8. The second game's event sections keep their keys and the surrounding text.
9. Search respects case. Regex keeps Cyrillic suffixes after a numbered group and flags Cyrillic word boundaries.
10. After saving, Undo and Redo restore both languages inside a map for search and the next save.
11. Opening a changed map before saving shows the draft. Closing it without saving keeps the replacement.
12. Undo and Redo name a changed map opened later and wait for its tab to close. No part changes meanwhile.
13. A closed map restores only changed record pages and outer bytes. A conflict names page or map and stops the step.

## Code

| kind | its one builder | change |
|---|---|---|
| text search | `mapInspectionEdits.WalkTexts` | One visit over the open documents and the project file view for search, preview and write |
| search window | `MapEditor.menuItems`, `promptTable` | Show the count and a scrolling list with skips and refusals first |
| map fields and pages | `mapedit.Editor.SetTextField`, `messageValue`, `withPage` | Stage field, part and section changes on copies |
| mod rows | `pageRows.step`, `kindFiles.editRows` | Write strings, settings labels, wear position names and notes into the draft |
| dialogue | `mod.WriteDialogue`, `mod.RewriteValues` | Change just the text values of map and town files |
| install file | `mod.DraftInstallFile` | Check the changed text before keeping it |
| history | `prepareWorkspace`, `commitWorkspace`, `travelWorkspace` | Check changed pages separately from the map and restore the group in one step |
| map record | `textMapDraft`, `exportPageTree`, `mapBytes`, `withTexts` | Write the displayed page over the draft and keep the other language |

## Proof

| test | rules |
|---|---|
| `TestReplaceTextDryRunListsTheHitsAndChangesNothing` | 1, 3 |
| `TestReplaceTextInOneLanguageWritesTheModStrings` | 2 |
| `TestReplaceTextOverTheMapAndTheStringsTakesOneUndoStep` | 6 |
| `TestModTextSourcesSharePreviewUndoAndSave` | 1, 2, 3, 4, 5, 6, 7, 9, 10, 11, 12, 13 |
| `TestTextSectionsAndFieldLimitsUseOneDraft` | 5, 6, 7, 8, 10 |

Release tests at the release: none.

## Open debt

- none
