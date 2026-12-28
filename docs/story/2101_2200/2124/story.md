# Edit and preview a mod script

## Result

A mod author can open a script or start with a working example in the editor.
Check names the failing line and a click takes the author there.
Preview shows the window with sample data before a mission starts.
An unfinished script can be saved and corrected later.

## Authority

- Owner: «Делай остальные 5 для модов». Extend the script API and keep invented rules in scripts.

## Rules

1. An unpacked mod lists its scripts. The first example sets API 2. A further example leaves the entry alone.
2. Check loads the entry and its imports from drafts. A click goes to an error line only in the open mod.
3. Preview cycles through windows with sample data and no writes. A failed window shows its error.
4. Save mod accepts script errors even without a map. An example in an existing manifest can raise the API.
5. The general read, set, check and frame commands serve the same page. Checking leaves an open map unchanged.
6. Undo and redo of a title keep outside script edits. Saving a conflicting draft keeps a named copy of the disk file.
7. Check and Preview say when the script text in the editor differs from disk, even on a load error.
8. Paste, copy and cut preserve tabs in scripts. Paste still filters other control characters except line breaks.

## Code

| kind | its one builder | change |
|---|---|---|
| Mod page | `modScopePages`, `workspaceScopeRows` | Scripts with the multiline field and file groups |
| Project files | `editKind`, `rebaseHistory`, `keepDiskFiles` | Refresh unchanged scripts and protect outside work |
| Input | `modKey`, `editorPaste` | Route Save mod and keep script indentation |
| Manifest | `manifestBytes` | Keep the declared API and record the example's API |
| Mod load | `loadProject`, `modrt.Load` | Put script, manifest and settings drafts in the held folder view |
| Report | `ModCheckLines`, `modSpec` | Link a failure to the script text field |
| Window | `SetModScreens`, `modPage`, `settingsPicture` | Compose a picture from a separate sample snapshot |
| Editor commands | `readAddressPage`, `modSetField`, `readCheckAt` | Address the script page and its report |

## Proof

| test | rules |
|---|---|
| `TestModScriptDraftChecksAndPreviewsWithoutAMap` | 1, 2, 3, 4, 5 |
| `TestModScriptUndoAndCheckKeepTheMap` | 1, 2, 4, 5, 6, 7 |
| `TestModWindowClickOnAnotherFieldAppliesTheTypedField` | 2, 8 |
| `TestEveryDraftedKindRowIsReadByEachReader` | 4 |
| `TestSaveKeepsTheWorkWhateverRefusesIt` | 4 |
| `TestEditorCommandToolsComeFromTheTable` | 5 |

Release tests at the release: none.

## Open debt

none
