# Divergences: simulation

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6430 | scripts / action 27 and check 22 on dead or off-map units, both games | - | `R2-ENGINE-4297`, `R2-ENGINE-4490` (High / Medium) and `R2-ENGINE-4491` (Medium): no body read refuses a fallen or an off-map unit; an accepted move stands the unit down, state +0x54 = 0 and order 0xc, a dead one included; a computer's unit then gets Guard. `R2-ENGINE-3746` (High / Medium): no campaign script uses action 27. First game: `AI-SCRIPTGUARD-625` and `TRIG-CELLRESULT-133` (High / Medium) name no such test either; the accepted move ends in the same reset (`MOVE-129`, `AI-535`) | In both games action 27 and check 22 move the unit and stand it down (`moveScriptedUnit`), and action 27 gives a computer's unit Guard either way. This is built for living units: a dead unit is moved and stays dead, its state is not set back from 0x10 to 0 | FIDELITY-DEBT | Only the dead unit's state differs; no campaign map reaches it. This engine keeps no state of a dead unit apart from his being dead, so the store needs a new saved field | Action 27 on a dead unit stores state 0 | OPEN |
