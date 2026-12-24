# Divergences: campaign

State: accepted, open to change. Game: second game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7152 | ROM2 campaign / a mod's message page beside its map | - | `R2-ENGINE-050` (Medium): message `0x433` builds `event%d` and takes that section of the loaded mission text; no claim reads a page of its own per message | A mod serves `maps/<stem>.text/eventNN.txt` as the mission's `main/text/battle/m<N>/eventNN.txt`; the second game reads that page first and the mission text section when there is none. The installed `main.res` holds no such page | DEVIATION | A mod's pages serve its missions in both games | A claim that the second game reads a page per message, or an owner word | OPEN |
| DIV-7212 | second game mods / a replacing mission row with its own party | - | No claim: the original has no mods. `R2-ENGINE-422`: a win adds the shipped departures to the open places | A `replace` row with a `party` or `guest` is played by the main party, as an added mission is; its `gold` is not used and the check says so. In the first game the named party plays it while the main party waits | DEVIATION | The second campaign has no place for a waiting guest party: its town save and its win rows hold the main party alone, so such a row did not open | A guest party built for the second game: its wait, its return on a win, and its save | OPEN |
