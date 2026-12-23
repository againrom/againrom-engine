# Divergences: characters

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6880 | ROM1 award / the second refusal by the victim's owner | - | `MAGIC-ITEMTRAIN-116` and `HERO-XPKILL-203` (High for the tests): the blow award and the kill award refuse when the victim's owner word `+0x5c` and the session flag are both nonzero; `UNIT-OWNER-009` leaves `+0x5c` unnamed `UNIT-675` (High / Medium) names the word: Player `+0x5c` is 1 when his relation to the map's Player "Self" has bits 0 to 2 clear at the map's load, in multiplayer only; the kill and blow awards for that Player's units then pay nothing, the cast award does not read it | An award asks only that a computer player own the victim, in both games (`payExperience`); the `+0x5c` test is not built | UNKNOWN | The word is read now and not built: it needs a mark on the Player in the World and in a save. The second game marks the units themselves (`DIV-4446`) | The build of the mark | OPEN |
