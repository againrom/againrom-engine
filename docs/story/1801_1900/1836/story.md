# A second-game mission save keeps unit commands, Player tables and preferences

## Result

A mission save of the second game's original, loaded and saved again, keeps every living unit's command: its sight of
the invisible, its last range, whether it holds a post, and the bytes no current state writes. It keeps every Player's
kill grades, preferences, formation and automatic-casting mask, and a building caster's last two bytes. Play changes
what it changes and leaves the rest. First-game saves are unchanged.

## Authority

- Owner: «вот вопросы, сперва проверить, затем доисследовать, затем внедрить».
- Detector: `R2-ENGINE-777`, `R2-ENGINE-832`, `R2-ENGINE-1001`, `R2-ENGINE-1795`, `R2-ENGINE-2281`.
- Range: `R2-ENGINE-397`, `R2-ENGINE-653`, `R2-ENGINE-937`, `R2-ENGINE-1106`, `R2-ENGINE-1142`, `R2-ENGINE-2190`,
  `R2-ENGINE-2191`.
- Post: `R2-SESSION-337`, `R2-SESSION-338`, `R2-ENGINE-823`, `R2-ENGINE-824`, `R2-ENGINE-883`.
- Payload and references: `R2-ENGINE-209`, `R2-ENGINE-937`, `R2-ENGINE-541`, `R2-ENGINE-2392`.
- Player: `R2-ENGINE-675`, `R2-ENGINE-677`, `R2-ENGINE-772`, `R2-SESSION-150`, `R2-SESSION-152`, `R2-SESSION-164`,
  `R2-ENGINE-2310`, `R2-ENGINE-2312`, `R2-ENGINE-361`, `R2-ENGINE-2042`. Caster: `R2-ENGINE-1011`.
- Divergences: `DIV-4490` closed; `DIV-4471`, `DIV-4479`, `DIV-4172`, `DIV-5385`, `DIV-4305`, `DIV-4718` narrowed;
  `DIV-5689`..`DIV-5692` open; `DIV-5693`..`DIV-5698` unused and returned.

## Rules

1. A creature's command byte +0x71 is its detection radius; LOAD takes it and SAVE writes the live one.
2. A Human keeps the loaded +0x71; a new Human's is 1.
3. The loaded range +0x14 stays until an order resets it; then a SAVE writes the live cast's or the reset's.
4. A loaded post, zero included, is written back until play stores another.
5. The rest of a loaded command is written back; an order reset zeroes +8, +0x50 and +0x60.
6. Each of the seven references takes its record's key in the new file; one with no record keeps the loaded key.
7. Each Player keeps its own kill grades, byte zero and unmapped IDs included; a changed count replaces its byte.
8. Each Player keeps its own 36 preference bytes; a new Player's mask is 0xff.
9. Each Player record's formation byte becomes its slot's live formation, and SAVE writes the live one.
10. A stored automatic-casting setting is written over the loaded mask.
11. A building caster keeps its last two bytes; a caster the map builds holds zero.
12. The engine document's LOAD and SAVE write the same fields.

## Code

| kind | its one builder | change |
|---|---|---|
| Unit command writer | `pkg/formats/sav/engine_form.go` `writeCommands` | `CommandKeep` over the engine order's fill |
| Unit command reader | `pkg/formats/sav/actorgraph.go` `ActorRecord` | whole command, spell slots |
| mission holder | `pkg/sim/rom2missionsavebinary.go`, `currentrom2policy.go` | commands and Player tables |
| Group and order import | `pkg/game/originalgroups.go` `applyOriginalGroups` | `ImportSavedCommands` |
| Player tables | `pkg/game/savkillgrades.go` `secondPlayerTables` | every Player, loaded bytes under current |
| campaign holder | `pkg/game/secondkeptrecords.go` `secondKeptRecords` | 36 preference bytes, grade byte zero |
| formation | `pkg/sim/formation.go` slots | `ImportPlayerFormation` |
| caster document | `pkg/game/buildingcasterdocument.go` | `Tail` |

## Proof

| test | rules |
|---|---|
| `TestSecondCreatureDetectorLoadsAndSaves`, `TestSecondCreatureDetectorSavesTheTemplates` | 1 |
| `TestSecondHumanCommandKeepsItsDetectorByte` | 2 |
| `TestSecondCommandRangeKeepsTheFileUntilAnOrderResets`, `TestCommandKeepWritesTheRangeOfItsOrder` | 3, 5 |
| `TestSecondCommandPostKeepsItsPresence` | 4 |
| `TestSecondCommandPayloadAndReferencesSurviveASave` | 5, 6 |
| `TestSecondCommandSpellReferenceFollowsTheBook` | 6 |
| `TestSecondPlayersKeepTheirOwnKillGrades`, `TestSecondKillGradesOverlayACountThatChanged` | 7 |
| `TestSecondKillGradesKeepUnmappedBytes` | 7 |
| `TestSecondPlayersKeepTheirPreferenceBytes`, `TestSecondPlayersKeepTheirFormation` | 8, 9 |
| `TestSecondPlayersKeepTheirAutoCastMask` | 10 |
| `TestSecondCasterKeepsItsLastTwoBytes`, `TestBuildingCasterTailSurvivesTheWorldForm` | 11 |
| `TestSecondUnitAndPlayerRecordsOnlyRoundTrip`, `TestSavedCommandsAndPlayerTablesSurviveBothForms` | 12 |

Release tests at the release: the second-game mission release save witnesses.

## Open debt

- A loaded corpse's command is not kept: DIV-4479, DIV-5385.
- Order, state, phase and target archived after the target is gone (`R2-ENGINE-2392`): DIV-5692.
- Group state through a mission start's first SAVE (`R2-ENGINE-2393`): DIV-4471, DIV-5689.
- Precedence of the archive mask on a cold LOAD (`R2-SESSION-562`): DIV-5691.
- Other classes in the extra list (`R2-ENGINE-2394`): DIV-4172.
