# The two modes of the editor

## Result

The map editor has a Map mode and a Mod mode, and one switch under the top bar goes between them.
The Mod mode fills the work area: everything the mod holds is listed at the left, its pages stand at the right.
On a map of a mod every palette opens with a group of the mod's own things, and a button leads to the armed one.
A creature the mod holds has a page with its name, its pictures and its figures.
The map comes back as it was left: place, palette, armed thing, selection and undo.

## Authority

- Maintainer: a map screwed to a mod shows that it is, and has access to everything of the mod.
- Maintainer: the switch and the home stand in a row of their own under the top bar.
- Maintainer: a creature of a mod opens on a small page with its name, picture and figures.
- Maintainer: nothing the editor finds wrong stops a save.
- Maintainer, by the approved mockup: on a map of no mod the switch leads to the window that adds the map to one.

## Rules

1. When the switch, W or F7 is used with a mod open, the other mode shows; with nothing open the switch is grey.
2. When the Mod mode shows, the map takes no press, no key and no undo, and the map entries of the bar are grey.
3. When the Map mode comes back, camera, palette, armed thing, selection and undo are as they were left.
4. When the Mod mode comes back, it shows the page it was left on.
5. When a field of the mod holds the keyboard, W types a letter and F7 still switches.
6. When a map of a mod is open, the mod's things stand first in the palette that takes them.
7. When a thing of the mod is armed, its button opens the page of that very record, whatever another one is called.
8. When a figure of a creature is typed on its page, the mod's record takes it and the list marks it unsaved.
9. When a tool names a mode, the window switches as for the person; answer and state name the mode that stands.
10. When a record of the mod is renamed, the armed thing stays that record.
11. When the switch is used on a map of no mod, the window that adds the map to a mod or makes one of it opens.
12. When a map, the map list or the start page is opened, the Map mode shows it, a new map fitted; a mod, its Mod mode.
13. When an imported creature or building is renamed, it is the mod's own; the palette offers the other game's again.

## Code

| kind | its one builder | change |
|---|---|---|
| mode of the window | `pkg/ui/mapeditormodes.go` modMode | read from the shown window; the switch and the keys use it |
| mod window | `pkg/ui/mapeditormod.go` modSpec | docked over the work area; no Close, no stretch |
| left list | `pkg/ui/mapeditormodlist.go` turnTree | lists the maps or the mod's things |
| list of a mod's things | `pkg/game/mapeditormodlist.go` ModContents | reads the rows of the mod's pages |
| page of rows | `pkg/game/mapeditormodrecord.go` pageRows | one more value: the Creatures page |
| palette group | `pkg/ui/mapeditorplace.go` placeGroups | the mod's own group comes first |
| which choices are the mod's | `pkg/game/mapeditormodown.go` ModOwn | one answer for every palette, by record |
| window tools | `pkg/ui/mapeditorcommands.go` windowCommand | one more row: `editor_mode` |

## Proof

| test | rules |
|---|---|
| `TestModeSwitchKeepsTheMapAndTheModPage` | 1, 2, 3, 4, 12 |
| `TestModWindowKeepsFieldKeysFromTheMap` | 5 |
| `TestAModsCreatureStandsFirstAndOpensOnItsPage` | 2, 3, 6, 7, 8, 9, 10, 11, 12, 13 |

## Open debt

- A brush armed on one map is let go when another map is shown from the Mod mode.
- The mod's character adjustments of a mission start are on their page and not in the list.
- A creature cannot be taken out of a mod on its page.
