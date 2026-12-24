# Divergences: saves entities

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-3789 | saved Groups / script Group selector after LOAD | Match the original | `SAV-1810` (High / Medium) and `SAV-1338` (Medium): after LOAD a script node reaches the last Group with its id in Player, then Group order. `AI-366` (High): the node holds the pointer it resolved. `SAV-1251` (High / Medium): SAVE deletes the empty Groups of some Players from the live game. `TRIG-276` (High / Medium): a node keeps a deleted Group's pointer; the deleting routines read neither clear nor renew it before LOAD (Medium; writers not counted). Its order uses freed memory (Medium). Removal and SAVE leave a computer's empty Group. | `resolveSavedGroups` takes the last carrier of the id in the same order and resolves at each use, so after a Group is removed the next carrier answers. Engine-made Groups never carry a scripted id | DEVIATION | The original's node reads freed memory, which has no rule to build; here the next Group with the id answers | None while the claim stands | OPEN |
