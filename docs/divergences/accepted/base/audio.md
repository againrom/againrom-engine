# Divergences: audio

State: accepted, open to change. Game: both games and the engine's own surfaces. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6863 | client / a strike loaded inside a live cast run | - | `ANIM-313`, `ANIM-135` (High): a 0x72 that meets a nonzero run counter is dropped, so the caster's run plays to its end and that strike has no run. `R2-ENGINE-704` reads the same test for 0x86 in the second game; its strike arm is not read there | The strike's run replaces the cast run on the tick its wind-up is loaded, in both games. A cast admitted inside a live run has no run and no sound, as in the original; a blow's run it falls into plays to its end and still lets its missile go. A blow's sound comes only while its wind-up lasts, so a blow whose `AttackDelay` lies past the wind-up stays silent, with or without such a cast. A dropped cast that is saved after the live run has ended and before its release shows its run after LOAD | DEVIATION | The original drops the second run whatever it is; here a strike without a run would lose its shot, because the shot leaves on the run's clock | The shot leaves on the strike's own delay, and a strike that meets a live run gets no run | OPEN |
