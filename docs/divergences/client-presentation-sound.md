# Divergences -- Client -- presentation, sound

2 row(s). Part of the split described in `docs/DIVERGENCES.md`: read that file first for what a row means, what each column holds, and how a row is found.

## Divergences

Implementation and researched ROM1 behaviour differ, or the owner ruled against a claim.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|

## Authored where research is silent

No claim answers the question, so the implementation authored one.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-501 | client / spell message sound ordering relative to transient-object construction | — | `VIDEO-SFX-019` establishes the `500+picture` selectors, non-null and picture-51 gates, and the fixed phase-8 storm arm. It explicitly leaves all three client tails' ordering relative to object construction Unknown. `MAGIC-AREADRAW-049` establishes one blast message and one staged message per accepted cell; `ANIM-314` (High): an odd picture's 0x86, an 0x8b and an 0x8c build and insert their object and then make one sound request, none for picture 51 or a null sample; an even picture's 0x86 requests no sound in the arm. The cast sound is the caster run's hook (`ANIM-105`) | A book cast other than Teleport and a mage's staff cast play the even-picture selector at the source when the cast is applied, besides the run's hook; a first-game Teleport sounds from the run alone and a fighter's weapon spell not at all. A blast effect selector plays at the target when its transient burst begins; a staged selector plays once per reported accepted cell when that cell object is created. Picture 51 voices slot 551 when its common projectile driver reaches actionphase 8, including an ordinary SAV LOAD before that boundary. A record saved at or beyond actionphase 8 does not replay the cue. | UNKNOWN | The object precedes its one sound request in the original and both fall in one tick here. The even-picture sound at the source has no counterpart in the original's message arm; it stays because this build starts a book cast's run when the cast is applied, not when it is admitted, and because a run whose charge is not longer than the class `AttackDelay` never reaches its hook, so without it such casts are silent | A story that starts the cast run at the admission and plays it by the class's Attack list, after which the hook alone sounds | OPEN |
