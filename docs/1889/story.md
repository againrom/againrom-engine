# The Towns page edits a tavern quest as a form

## Result

A modder edits a tavern quest on the Towns page of the mod window: the mission is picked from the mod's missions
by key, the talk from the mod's dialogue folder with a button that opens it in the dialogue editor, the lifetime
is a number and the town a choice where the empty one is Plagat. Conditions are added by kind, edited and removed,
each change one undo step; a value the game would refuse is refused in the window's words. The dialogue tools
reach the mod's own dialogue folder, and a talk a row names cannot be deleted.

## Authority

- Owner: OWNER-RULINGS «Tavern quests»; `DIV-6058` (the row's key, talk, conditions and lifetime).
- Seat note on the audit at c53a4380 item 5: one reader for a draft dialogue folder.

## Rules

1. The row's mission is a choice over the mod's mission rows with a key; 0 clears the key.
2. The row's talk is a choice over the mod's `dialogs/` files; its button opens the talk in the dialogue window.
3. Add condition appends a won, global, chapter, companion or hero condition to an offer; each shows its fields.
4. A condition's fields and its Remove change the row; lasts and the town ("Not stated (Plagat)") too.
5. Each change is one undo step; the launch check's refusal is the window's refusal and changes nothing.
6. The saved mod loads with the row as the page wrote it, its town left absent when not stated.
7. The four dialogue tools take `folder = "dialogs"`; without it they read and write the map's folder as before.
8. A talk with a reply page is refused; deleting a talk a row names is refused naming the row.
9. The map's dialogue folder, the mod's `dialogs/`, the draft check and the game read through one folder reader.

## Code

| kind | its one builder | change |
|---|---|---|
| towns page offer fields | `pkg/game/mapeditormodtowns.go:399` tavernQuestFields; edit `:1014` editOffer | key, talk, open, town |
| offer condition fields | `pkg/game/mapeditorhandout.go:207` offerConditions, every table | when list by kind: `pkg/game/mapeditormodtowns.go:473`, `:522`, `:565` |
| offer row value | `pkg/game/mapeditorhandout.go:502` editHandout, `:637` tavernQuestValue; `pkg/mod/towns.go:501` | kind by data |
| page rows | `pkg/game/mapeditormodtowns.go:739` townsRows | nested `when` kind `:756`, offer and inn |
| dialogue folder reader | `pkg/mod/missions.go:984` DialogueFolder | map `pkg/game/mapinspectiondialogue.go:83`, mod `:648` |
| dialogue write check | `pkg/game/mapinspectiondialogue.go:429` admitDialogue | both folders' writers |
| dialogue host | `pkg/ui/mapeditordialogue.go:135` dialogueHostIn, `:935` openDialogueIn | mod folder `pkg/game/mapinspectiondialogue.go:632` |
| dialogue tools | `pkg/ui/mapeditorcommanddialogue.go:29` folder argument | drafts `pkg/game/mapinspectiondialogue.go:61` |

## Proof

| test | rules |
|---|---|
| `TestReadWriteTownsPage` (tools in `dialogs`, form fields, window Apply, save and load) | 1, 2, 3, 4, 5, 6, 7, 8, 9 |
| `TestModRowPagesAreOneTable` (the row's add field) | 3 |

Release tests at the release: none; the page and tools are editor surfaces with fixture mods.

## Open debt

- A companion condition's edit is proved only by its refusal: the fixture mod's catalog holds no character.
- A talk named only by digits reads as a choice number in `talk`; a name with a letter is unambiguous.
