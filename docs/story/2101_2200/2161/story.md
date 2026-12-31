# Scripts know the players of a map and their diplomacy

## Result

A script lists the players of a running map with `get_players`.
It reads how one player treats another with `get_relation` and changes it with `set_relation`.
All three work in both games, alone and in network play.
In the example truce a hostile side with few units left makes peace with the player who beat it.

## Authority

- Owner request for a call that lists the players and for calls of their own that read and change diplomacy.
- Owner decision that a unit names its player as `owner`.
- AI-DIPLO-086: a change of a relation interrupts nothing that is under way.
- HERO-XPCELL-202, HERO-XPKILL-203: a blow an ally survives gives no experience, his death does.

## Rules

1. The players are those the map lists, by number. A map with no list has its persons and the owners of its units.
2. A person who left stays in the list and is not playing. `spawn_unit` reads the same list and refuses him.
3. `human` and `playing` are True or False everywhere. `units` counts living units on the map now.
4. A window, map line or press gets None as `units` of every player but its own.
5. `name` is the name the game shows. An event or a map press that acts cannot read it, and `-check` names such a read.
6. A relation is directed. The hostile bit wins over the allied one, and a player is his own ally.
7. A number no player has is an error in `get_relation`.
8. `set_relation` writes one direction as instant 10 of a map script does. The six higher bits stay.
9. The same relation again changes nothing and is no refusal.
10. A player the map lacks, one who left and the same player twice are refused with `owner`.
11. A person's row in a network game and a session of fixed diplomacy are refused with `diplomacy`.
12. A refusal changes no byte and takes no draw. The function stops and the trace names the reason.
13. An unknown word is an error. `-check` finds it when the script writes it as a literal.
14. A drawing function cannot change a relation. A button is refused, `-check` warns. In a town all three calls fail.
15. A side set to hostile attacks. A side set to ally chooses its former enemy no more.
16. `spawn_unit` without an owner finds the hostile side by the reading of 6.
17. Two players and a loaded game stay equal. A save opens with the mod off and keeps the relation.

## Code

| kind | its one builder | change |
|---|---|---|
| list of players | `pkg/sim/playerrelations.go` mapPlayers | one list for `get_players` and `spawn_unit` |
| reading of a relation | `pkg/sim/playerrelations.go` relationOf | one function for `get_relation` and the owner of a new unit |
| write of a relation | `pkg/sim/relations.go` changeRelation | instant 10 and `set_relation` share it |
| acting call | `pkg/modrt/action.go` action | `set_relation` with the refusals of `spawn_unit` |
| where a script may call | `pkg/modrt/callplaces.go` callRules | a row for `set_relation`, and the reads stand with `cell` |
| page reads | `pkg/modui/reads.go` Reads | a page is drawn anew when a player or relation it asked about changes |

## Proof

| test | rules |
|---|---|
| `TestScriptsReadAndChangeRelations` | 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 15, 16, 17 |
| `TestUnitsAndCellsInPagesAndChecks` | 4, 5, 13, 14 |
| `TestEventCallsReachTheWorld` | 1, 3, 5, 6, 7, 10, 13, 16 |
| `TestTownCommandsStopAtTheFailingLine` | 14 |
| `TestScriptCheckNamesCallsSettingsAndMemory` | 14 |
| `TestScriptFieldsMatchGuide` | 3, 5 |
| `TestAnAvengerStandsWithItsModOff` | 15, 17 |

## Open debt

none
