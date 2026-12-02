# Mod window start screen, in-place editing, unpack, and inline EN/RU texts

## Result

Opening the map editor mod window without a mod now shows a start screen where a modder creates a new mod in
the mods folder or opens any folder or packed mod listed there. Any mod folder opens writable and saves in
place, writing editor ownership on the first save, while packed mods offer to unpack beside themselves.
Overview and Texts tabs are gone: each text is edited in one input, in the editor's own language, and
load refusals show on the start screen while refusals and page warnings show in the mod window status line.

## Authority

- Owner: «главный экран — создать новый мод + папка мода / либо выбор существующего»;
  «моды открывают "только для чтения", очень хочется это обойти»; «функцию Обзор убираем»;
  «функцию Тексты убираем».
- The map editor is Againrom's own authoring tool; no ROM1 claim or divergence row applies.

## Rules

1. With no mod open, W shows the start screen with New mod, a list of mods in the mods folder, and Open other.
2. Creating a new mod writes the mod folder and manifest directly in the mods folder with no open map required.
3. Any existing mod folder opens writable in place and writes its editor ownership record on the first save.
4. Opening a packed archive asks to unpack beside it, asks before replacing an existing folder, and keeps it.
5. Every translatable text field shows one input in the editor's language; a one-language mod loads in every language.
6. Overview and Texts tabs are absent; load refusals show on the start screen, refusals and warnings in the status line.
7. The install write guard still refuses creating, saving, or unpacking a mod inside forbidden install folders.

## Code

| kind | its one builder | change |
|---|---|---|
| mod window pages | `pkg/ui/mapeditormod.go`, `pkg/ui/mapeditorworkspace.go` | drop Overview and Texts; add start screen and status-line issues/warnings |
| paired EN/RU inputs | `pkg/ui/editorpopup.go`, `pkg/game/mapeditormodtexts.go` `langTextPair` | one text input row builder (editor language) used by every translatable field |
| mod open route | `pkg/game/modmapsave.go` `SetMod`, `pkg/game/mapeditorpackage.go` | drop `copyOnly`; prompt unpack on packed `.res`; add `closeMod` |
| mod folder writer | `pkg/game/mapeditorpackage.go` `saveWorkspacePackage` | create new mod, save unowned folder in place with record, and unpack |
| start screen & status | `pkg/game/mapeditormodstart.go`, `pkg/game/mapeditormodoverview.go` | list mods with refusal lines; expose `ModStatus` instead of Overview |
| file pickers | `pkg/ui/mapeditormod.go` via `pkg/pathdialog` | Open other and Ctrl+O open the existing picker |

## Proof

| test | rules |
|---|---|
| `TestStartScreenNewModCreatesInModsFolderWithNoMapOpen` | 1, 2 |
| `TestStartScreenListsModsAndLoadRefusalLines` | 1, 6 |
| `TestEditorOpensAModWithNoMapOpen` | 3 |
| `TestMapEditorWorkspaceImportsManualModAsAnOwnedCopy` | 3 |
| `TestPackedModUnpacksAndAsksBeforeReplacingExistingFolder` | 4 |
| `TestEditorOpensAPackedModReadOnly` | 4, 6 |
| `TestInlineMissionTextFieldsShowOneLanguageAndWalkUndoRedo` | 5 |
| `TestInlineMissionTextsSavePublishAndShowBothLanguages` | 5 |
| `TestTextFieldsOnScreensAndItemMaterialsShowTheEditorLanguageOnly` | 5 |
| `TestRussianOnlyMaterialNameLoadsOnBothBases` | 5 |
| `TestModPagesAnswerPressesThroughTheInputPath` | 5, 6 |
| `TestInstallGuardRefusesNewModAndUnpackInsideInstall` | 7 |

Release tests at the release: `TestReleaseModWindowEditsAndSavesWithNoMap` (EN and RU installs).

## Open debt

- none
