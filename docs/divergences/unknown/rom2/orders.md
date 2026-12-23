# Divergences: orders

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-4908 | ROM2 orders / a turn begun by a unit whose group falls asleep | - | `R2-ENGINE-057`, `R2-ENGINE-542` (High for the branches), `R2-ENGINE-2998` (Medium) and in the first game `AI-350`, `AI-364` (High): the executor refuses a unit of an inactive group only with progress byte `+9` = 0; a strike, cast, step or hold under way runs to its end. The claims name no turn | In both games a unit of a sleeping group ends the step, strike or cast it began and starts no other until the group wakes; one admission answers for the walk, the strike, a waiting cast and a pending order (`admission.asleep`). A begun turn runs to its end as a step does (`advanceTurns`; `TestSleepingGroupEndsWhatItBeganInBothGames`) | UNKNOWN | Missing fact: whether a turn under way with progress byte 0 goes on in an inactive group. The step is taken as its model | A claim, or a run of the original, that reads the facing of a unit whose group goes inactive during a turn in place | OPEN |
