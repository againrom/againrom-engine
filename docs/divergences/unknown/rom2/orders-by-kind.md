# Divergences: orders by kind

State: unknown. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-6424 | ROM2 collect / the receiver of the order and the empty search | Owner observation of the original, as `DIV-4882` and `DIV-4884`: P makes one selected hero collect | `R2-ENGINE-1183`, `R2-ENGINE-2977`, `R2-ENGINE-4397` (High / Medium / Unknown): a search that finds nothing gives the receiver order 0xc at its cell. What that order does to a unit on a walk is not read | A press whose search finds nothing queues nothing, so the member keeps its walk (`TestSecondGameCollectWithAnEmptySearchKeepsTheMemberOrder`), while the repeat after a take ends at Stand Ground (`collectNext`) | UNKNOWN | The one receiver agrees. The kept walk is the owner-observed hotfix; by the claims the order changes | Run of the EN original, any mission: order a hero on a long walk, press P with no sack within reach, and look whether he stops; record his order byte and cell each tick | OPEN |
