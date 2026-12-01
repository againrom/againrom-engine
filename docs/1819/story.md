# A second-game map works inside a mod project

## Result

A second-game map opened from a mod project now has the mod window's map list, map tabs, save
into the mod and variable labels. Its pages are the mission text sections and are drafted as the install file the
mod replaces. Labels are written beside the map, and the map bytes are never touched by them. An unedited map
saves byte for byte.

## Authority

- Owner: «Делай паритет»: the second game's editor matches the first game's; its shape is the whole.
- `R2-ENGINE-2113`: the second game's map holds no register names, so a label is editor data only.
- The first game keeps labels in a file beside the map (`mod.MapLabelFile`); the second game does the same.

## Rules

1. When a second-game map opens in a mod project, it offers map tabs, save into the mod, the mod map list and actions.
2. When the mod window lists maps, no guest Make mission is offered where no guest mission exists.
3. When second-game maps of a mod open, they show as tabs and switch.
4. When a label is set on a second-game variable, the map bytes stay and the labels file is written beside the map.
5. When a second-game page is edited, the project drafts the install text file and no page file of the map holds it.
6. When a second-game map is saved into the mod unedited, the written bytes equal the opened bytes.
7. When the map is a first-game map in a mod project, its seams, saved bytes and workspace are as before.

## Code

| kind | its one builder | change |
|---|---|---|
| editor row of a format | `editRows` in `pkg/game/mapeditrow.go` | `scopesOff` and eight seams |
| workspace | `prepareWorkspace` in `pkg/game/mapinspectionworkspace.go` | one tail; the row's store fills `Pages` |
| map save path | `save` in `pkg/game/mapinspectionedit.go` | labels and dialogues of every row |
| map tabs | `activateWorkspaceMission` in `pkg/game/mapeditorpackage.go` | section pages kept |
| mod window map list | `ModMaps` in `pkg/game/mapeditormodmaps.go` | offered by the row |
| mod window make-map actions | `ModMapActions` in `pkg/game/mapeditormodmakemap.go` | guest button by `guestRow` |
| save to the mod | `SaveIntoMod` in `pkg/game/modmapsave.go` | section text drafted as an install file |
| message store | `sectionFile` in `pkg/game/mapmessagestore.go` | the install path of a section |

## Proof

| test | rules |
|---|---|
| `TestSecondProjectMapOffersTheModSeams` | 1 |
| `TestSecondProjectModWindowListsAndMakesMaps` | 2 |
| `TestSecondProjectMapsOpenAsTabs` | 3 |
| `TestSecondProjectLabelsStayBesideTheMap` | 4 |
| `TestSecondProjectEditedTextIsDraftedAsTheInstallFile` | 5 |
| `TestSecondProjectSaveIntoModKeepsTheMapBytes` | 6 |
| `TestFirstProjectMapKeepsItsModBehaviour` | 7 |
| `TestMakeMissionOfAnUnusedMapGuestAndReplace` | 7 |

## Open debt

- The end-to-end save of an edited section into a mod needs an install run; the synthetic install fails the map check.
- The section draft is not in `ownDraftNames`, so a save on another map tab writes a held section edit (the text
  file is mod-wide).
- Store listing and the install's own page folders stay off.
