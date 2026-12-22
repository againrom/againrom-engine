# Divergences: menus

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-2124 | media menu / cutscene list contents and frame | - | VIDEO-075: the list shows cutscene.txt rows 0..N inclusive, N the stored Using VxD dword with floor 2; OK plays the selected cutpaths.txt directory. VIDEO-094 identifies message 0x43b, the R0820 sender and the list-OK repost. VIDEO-095: a matched -1 mission-path attempt raises N before open, after that invocation saves; viewing success is unnecessary. Five decoded direct callers have bounded event identities. MENU-077: the frame is 392x360 at (124,60) | The list shows the encountered catalog (DIV-1275) in the owner-screenshot frame, 400x362 at (120,62) | DEVIATION | Owner keeps the catalog and frame. Complete callers, initial list action and later raised-bound persistence remain Unknown | Owner direction on the catalog/frame; complete native caller/action and later-save tracing | ACCEPTED |
