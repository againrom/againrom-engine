# Divergences: audio

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-8077 | ROM2 music / Play after a stop whose fade has finished | - | `R2-ENGINE-840` (High/Medium): a later start does not clear the retained fade flag of a stopped player; what is heard then is Unknown. | Once the fade has run out it is dropped and the volume restored, so Play and the music of later screens play. | UNKNOWN | The claim fixes the flag and not the sound; keeping it silenced every later track. | A look at the original: Stop, wait for the fade, Play. | OPEN |
