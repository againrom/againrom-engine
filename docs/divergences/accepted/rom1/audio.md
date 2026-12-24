# Divergences: audio

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-1489 | human voice / a second death cry of a stage-1 corpse | Owner: a hero's hurt voice follows his sex and class, not his weapon; Danas with a bow and the hired healer sounded like Naira | `ANIM-126`, `ANIM-129` to `ANIM-132` (High; Medium that the table of 51 sites is complete): a full-state message on a corpse of stage 1 plays the death cry again. Two sites can send one without the stage: a heal by token 6 that leaves the health at or below 0, and token 11's caster mask. Whether play reaches them is Unknown | Wounds, the bleed and the fall play from the bank of the person's own sex and class; a mission entry and a LOAD play the cry once for each stage-1 corpse. No other full-state message replays it | FIDELITY-DEBT | The delivered part agrees with the claims. In a run of the EN original, not yet a claim, a companion at -9 was healed to 55 with no second cry. A heal that leaves the health at or below 0, and token 11, are not witnessed | One run of the first game: heal a fallen unit so that its health stays at or below 0, and listen for a second cry | OPEN |
