# The dead stay whole in a save

## Result

A dead person, creature or summoned one stays in the mission's record until the mission ends, also after the body
has vanished from the ground. A save writes him as he died: his state, the things still on him and the spells that
lay on him. Loading that save and saving again writes the same dead. A save made by the original keeps its dead
unchanged. Nothing on the field looks or plays differently.

## Authority

- `SAV-DEADLOAD-125`, `SAV-DEADLOAD-126`: the file holds the dead actor's own record with stage, health and timer.
- `SAV-DEADLOAD-130`: that record keeps its container and its references.
- `UNIT-650`: a record at the last stage stays on the dead list until the mission ends.
- `SAV-1787`, `MAGIC-304`, `MAGIC-399`: what the death does to the effects of the one who dies, first game.
- `R2-ENGINE-786`, `R2-ENGINE-1790`, `R2-ENGINE-830`: the same in the second game, and its dead list in the file.
- `DIV-7056`: what is not yet known of the first game's ended effects.

## Rules

1. When a body leaves the field, the World keeps the whole actor until the mission ends.
2. The body keeps the things still on it with their identity; one thing named at two places stays one thing.
3. A creature's only weapon, which it does not drop, stays on its body.
4. When death ends an effect, the first game's body keeps it as ended; the second game's body does not.
5. SAVE writes the record of a vanished actor from his body and no longer from the map.
6. LOAD gives the same bodies back, and the next SAVE writes the same records.
7. The dead of an original save are written back as they were read, with their things and effects, whatever stage
   the body is in. Only what the decay moves differs: health, stage and, at the end, the key.
8. A save of ours without the body's actor still loads: he is built once from his place on the map or in the party.
9. A vanished body is not drawn, chosen, struck, robbed or counted.

## Code

| kind | its one builder | change |
|---|---|---|
| dead actor of the World | `pkg/sim/deadbody.go` keepDeadBody | replaces the part that was kept before |
| World section of the dead | `pkg/sim/deadbodybinary.go` appendDeadBodies | the same section, whole bodies |
| effects at death | `pkg/sim/effect.go` expireBodyAttachments | what the body keeps is data of the game's decay row |
| dead record reader | `pkg/game/deadbody.go` deadRecordReader | one reader for saves of the original and of ours |
| loaded dead record | `pkg/game/currentdeadconstruct.go` keepLoadedFields | the whole record, on the field or not; `savform.go` addLoadedDead keeps the second game's words off it |
| killer of a loaded body | `pkg/sim/originaldead.go` ImportOriginalDeadActors | the record's killer is kept |
| order of the dead | `pkg/game/savdocument.go` importSavedDeadList | read from a second-game original too |
| dead record contents | `pkg/game/deadbodyrecord.go` deadBodyWriter | items and effects with their identity |
| loaded document of the dead | `pkg/game/savdocument.go` bodyRecords | a second-game original's dead are read from it too |
| actor record | `pkg/game/currentworldbuild.go` writeActor | writes the vanished from the body too |
| Outpost member | `pkg/sim/outpost.go` OutpostMember | its own template, the stored form unchanged |

## Proof

| test | rules |
|---|---|
| `TestDeadActorsCrossSAVEWhole` | 1, 2, 3, 4, 5, 6 |
| `TestReleaseOriginalDeadRecordsStayWhole` | 2, 6, 7 |
| `TestTerminalHumanContentsSurviveSAVColdLoadAndTicks` | 2, 7, 9 |
| `TestDeadBodyKeepsDepartedContents` | 1, 9 |
| `TestDeadBodyKeepsTheInnMark` | 2 |
| `TestReleaseDepartedUnplacedActorContentsSurviveSAV` | 5, 6, 8 |
| `TestReleaseOriginalDead1100TerminalUnitWeaponsRemainInert` | 3, 7 |

Release tests at the release: `TestReleaseOriginalDeadRecordsStayWhole`,
`TestReleaseDepartedUnplacedActorContentsSurviveSAV`, `TestReleaseTerminalHumanOriginalResaveContents`,
`TestReleaseSecondOriginalCorpseKeepsItsWeaponThroughSaveAndLoad`.

## Open debt

- `DIV-7056`: whether the first game leaves an ended effect in a dead actor's list.
- `DIV-7057`: the spells of an actor that died in play, and a second-game creature's name, are not in his record.
- A save of ours from before, whose vanished actor cannot be built again (no place on the map, or a map number used
  twice), still loads; the next save leaves that actor and his things out and says nothing.
- The type word of an effect on a second-game body has two rules, one for the World and one for the file. They were not
  compared for an effect without an end.
- `DIV-1187`: a dead flyer leaves no record.
