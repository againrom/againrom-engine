# Divergences: audio

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-7377 | windows / a press on a disabled button, first game | - | `TOWN-548` (High): every press of the base button class requests click01, without a check of its status. `R2-ENGINE-3933`: in the second game only an enabled button does | A press on a disabled button is silent in both games (`windowRun.press`, `pkg/ui/windowcontrols.go`). In the main menu and on the buttons of the shop it sounds, as claims read there (`MENU-532`, `R2-ENGINE-6064`, `SHOP-SOUND-136`) | DEVIATION | One press rule serves every window. A click from a button that does nothing tells the player nothing | A player asks for the sound of the original | OPEN |
