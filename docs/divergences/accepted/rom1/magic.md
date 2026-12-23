# Divergences: magic

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6835 | magic / first game: the tick a casting structure's shot is shown, and a cast between two steps | - | `AI-1579` (High / Medium): a casting structure's cast is admitted in the sub-tick of the pass and released one sub-tick later. `ANIM-491` (High): the admission sends the message of the shot. `AI-1580` (High / Medium): a fallen body not yet torn down can be the target. `MAGIC-872` (High / Medium): Heal at health -10 or below and Drain Life do nothing there | The draws are taken in the pass and the effect falls in the next step, as in the original. The flying picture and the sound start with the effect, one sub-tick late. Heal and Drain Life at a body of health -10 or below are dropped before the cast, so their sound and picture are missing | DEVIATION | Left: the shot of a casting structure is announced one sub-tick before it lands, and Heal or Drain Life at a body of health -10 or below shows its picture. Both need the saved admission phase of DIV-541, and no player sees one sub-tick | The pending cast announces its shot at the admission, together with DIV-541. | OPEN |
