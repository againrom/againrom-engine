# Network players check game files before play

## Result

Both players learn which game files differ before they start a map.
A player joining a running map sees the same check. The host plays on.

## Authority

- DIV-8075 keeps the existing game and language refusal.
- DIV-8076 requires the players to learn of different game data before play.

## Rules

1. The lobby and a running map check game and language, program, mods, game files and character name in that order.
2. An older program still gets the program version message in either direction.
3. Different rules prevent entry. The window names the files and tells the player where to reinstall.
4. A refused join leaves the host playing with the place free. He still sees map and players, also after a departure.
5. Text, pictures and sounds alone leave the data sums unchanged. A picture or sound mod need not match.
6. Both games take the rule sums once from the definitions they load, before any player opens a connection.
7. Only known file names appear, even when several files differ.

## Code

| source | games | contribution to the session |
|---|---|---|
| world.res (data.bin) | both | All eleven collections in order. Count every row, both parameter arrays, raw bytes and all strings, including unknown columns. Omit only group titles and the Buildings and Magic row names. These labels never select a row. |
| world.res (map.reg) | both | Terrain costs, constructor planes enabled, routing and scanning. Missing uses compiled costs and no constructor planes. |
| world.res (ai.reg) | both | Guard range, including the compiled floor when absent. |
| scenario.res (npc.reg) | both | Placement ids, hero flags and composed rows. Portraits and generator choices stay out. |
| world.res (itemname.pkt) | second | Item codes, the full flags byte, price presence and value, and all attribute bytes. |
| graphics.res (projectiles.reg) | both | Picture ids, homing and phase counts. |
| graphics.res (units.reg) | both | Shot id, delay, offsets, tile size, centres and selection dimensions. The second game also uses attack duration. |
| main.res (heropicture.txt) | both | Weapon row to hero class and match, including shield and mage forms. |
| ALM, map side files and running state | both | Host map sum and transfer, host snapshot on late entry. Object blocking comes from map planes and Buildings. |
| Character, settings and server configuration | both | Each sends its character and options. Host supplies launch settings, map rules and random state. |
| Program, profile and mods | both | Build covers policies and generator tables. Profile includes language. Marked mods compare separately. |
| scenario.reg, world map and town data | both | No campaign progression or hires at session entry. Shop records come from the map or compiled defaults. |
| objects.reg, structures.reg, sprites and audio | both | Drawing and playback. No picture bytes or sound names. |
| Item, hero and NPC texts | both | Display. The session map skips the campaign script name and hero bands. |

| kind | its one builder | change |
|---|---|---|
| definitions | `pkg/game/table.go` loadDefinitionsFor | Share decoded classes and projectiles. Keep installedRules on the table before in-memory mod changes. |
| flight rows | `pkg/game/flightinputs.go` installedPictureRows and installedClassRows | Feed the same decoded fields to the comparison. |
| guard floor | `pkg/sim/engage.go` GuardFloor | Share the effective value with the World. |
| session start | `pkg/game/netsession.go` newNetGame | Send eight fixed numeric fields on protocol /7. |
| refusal | `pkg/game/netsession.go` SessionStart.unlike | One ordered check at both doors. Group local file names by archive. |
| connection window | `pkg/ui/connectbox.go` connectionDialog | The guest sees the refusal across both columns. The host sees a wrapped, scrollable message below the map under Games. The Players list stays visible. Clearing the message leaves the map row alone. |

## Proof

| test | rules |
|---|---|
| `TestInstalledRuleFiles` | 1, 2, 3, 5, 6, 7 |
| `TestSessionChecksInstalledRulesBeforeEntry` | 1, 3, 4, 5 |
| `TestARunningMapRefusesAnotherBuildAndAThirdPlayer` | 1, 4 |
| `TestUnitRegistryIsParsedOnce` | 6 |
| `TestConnectionBoxesLeadFromAcceptToTheMapChoice` | 3, 7 |

Run `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP` in both games and languages at release.

## Open debt

- Check the longest refusal with installed English and Russian fonts.
- The second game's client shot also depends on a drawable sheet. The comparison cannot detect missing art.
