# Divergences: characters

State: unknown. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-2855 | detailed generator / the second row of the statistics card | - | `MENU-215` (High / Medium) leaves the `+0x74` child as the card of the final stage, and `TOWN-539` (High for the arithmetic, Medium for the place) puts its sheet at (12,238), the name centred on (84,256) and a second row, the record's string at `+0xf0`, at y 266 | The card stands at (12,238) with the name at (84,256). The next row is Body at y 282; nothing is drawn at y 266 | UNKNOWN | what the string at `+0xf0` holds for a hero who is being created is not read | A claim on the string at `+0xf0` on the character page | OPEN |
| DIV-6880 | ROM1 award / the second refusal by the victim's owner | - | `MAGIC-ITEMTRAIN-116` and `HERO-XPKILL-203` (High for the tests): the blow award and the kill award refuse when the victim's owner word `+0x5c` and the session flag are both nonzero; `UNIT-OWNER-009` leaves `+0x5c` unnamed | An award asks only that a computer player own the victim, in both games (`payExperience`); the `+0x5c` test is not built | UNKNOWN | The session flag is set only on a session map, and no claim names the writer or the meaning of `+0x5c`. The second game's claims state no such test | A claim that names owner word `+0x5c` and its writers, and whether the second game's award tests a counterpart | OPEN |
