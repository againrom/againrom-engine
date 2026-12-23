# Divergences: characters

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-1276 | pre-create / sparkle decoration | Animate the original generator sparkle | TOWN-216 and TOWN-223 identify Blind/sprites.16a, a zero-hidden frame and timer-driven position/frame; `MENU-365` (High / Medium): the paint picks a random point in one of five rectangles, three levels, amulet and OK, steps a frame after more than 63 ms and pauses 500 to 1004 ms; frame 1 lasts one paint | The place, the pause and the 63 ms step agree (`GeneratorSparkle`). Frame 0 and frame 1 each last a whole step, so a run is about two steps, 0.1 s, longer than the original's | FIDELITY-DEBT | frame 0 is a hidden step here, and the original leaves frame 1 after one paint | A run starts at frame 1 and leaves it after one paint | OPEN |
