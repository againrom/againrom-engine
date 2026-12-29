# Divergences: saves

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-2342 | Valuable Documents / high-bit kinds | - | `MISSION-DOC-021`, `SAV-CAMPAIGN-085` and `SAV-CAMPTAIL-070` describe the campaign pairs. `SAV-1783` (High) says every nonzero kind selects text. The owner saw the English original keep 4, 1000 and 26426 high-bit pairs bit for bit in order on resave and show each as text 1 for value 1 | SAVE preserves these pairs in place. The panel, grants and counters see only ordinary documents | DEVIATION | These pairs come from our trials. Showing them as pages would repeat document 1 for each pair | Revisit if a campaign uses high-bit pairs for distinct pages | OPEN |
