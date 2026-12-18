# The mod window explains its Screens and Settings pages, and a companion is part of a character

## Result

A map maker no longer finds a separate Companions tab: the companion rows (chapter, companion, the tavern talk that
makes it join) sit at the end of the Characters page under their own heading. The Screens page opens with a plain
explanation of what a mod screen and a menu action are, and every screen shows a preview as the game draws it. The
Settings page opens with a plain explanation that these are the mod's own player options, read by the mod's script.

## Authority

- Owner: «спутник скорее всего это подтип персонажа», «экраны тоже непонятно как этим пользоваться».
- Owner: «что такое настройка? где мы ее применяем?»; answer «как рекомендуем»: keep the page, explain it.

## Rules

1. The tab row has no Companions tab; the same rows are edited on the Characters page and saved to the same file.
2. The file format of the companion rows does not change; the page's own checks still refuse a row the campaign cannot run.
3. The Screens page starts with the explanation; each screen shows its menu entry, title and text as the game builds it.
4. The Settings page starts with the explanation that the mod's script reads the options and nothing applies them itself.

## Code

| kind | its one builder | change |
|---|---|---|
| editor page tabs | `pkg/ui/mapeditorworkspace.go` modPageWords, modHeldPages | Companions page held out of the tab row |
| companion rows | `pkg/game/mapeditormodcompanions.go` companionsFields | the Characters page appends them |
| mod screen | `pkg/game/modscreens.go` ModScreens | the editor preview calls it |

## Proof

| test | rules |
|---|---|
| `TestCompanionRowsLiveOnTheCharactersPage` | 1, 2 |
| existing page tests of Screens and Settings | 3, 4 |

Release tests at the release: none.

## Open debt

- Companion rows are a section of the Characters page, not of one chosen character: a row names a game character.
