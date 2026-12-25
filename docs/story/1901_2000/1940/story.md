# The mission frame paints its layers in the original's order

## Result

The mission screen now paints in the original's order: the map, the message lines, the popups that lie on the map,
the right column, the boxes opened over the screen with the darkening under them, then the pointer. A mission tip,
the multiplayer QUESTS card, the bottom bars and the chat line now cover the message lines where they meet; before,
the message lines covered them. The game menu, its shadow and the pointer are steps of the same list, so a headless
capture of an open menu now shows the dimmed mission under it instead of the menu alone.

Under an open game menu the picture holds still from tick to tick; it already did, and that is now witnessed.

## Authority

- Owner: «Восстановите всю машину слоев отрисовки оригинальной игры»; observation: the tip popup and the multiplayer
  quest card behave as one popup kind, the message log paints under them; card q-audit4-paint-layers: «Сделать вместе
  со слоями» (audit `pipeline/reviews/arch-audit-b5a71502.md` row 4).
- MENU-238, MENU-241, R2-ENGINE-4176, R2-ENGINE-4178: message lines, then the F12 box, then the map view's children.
- MENU-239, MENU-240, R2-ENGINE-4177, R2-ENGINE-4179: the children in list order; the tip is child 0x10;
  what the QUESTS panel is stays Unknown.
- MENU-237, R2-ENGINE-4175: minimap, command panel, character panel, filler. MENU-243: nothing else over the column.
- MENU-242, R2-ENGINE-4180: the darkening under a box; no idle repaint beneath it. AI-CURSOR-219, R2-ENGINE-4181:
  the pointer at every present.
- DIV-6339 (fixed child order), DIV-6340 (filler), DIV-6341 (tooltip), DIV-6342 (QUESTS card as a tip popup).

## Rules

1. When the mission frame is drawn, one list orders it: map, message lines, map popups and bars, column, boxes, pointer.
2. When a tip, the QUESTS card, a bottom bar or the chat line meets the message lines, it covers them.
3. When a game menu is open, its darkening, shadow and window are list steps in the window and the headless frame.
4. When the QUESTS card shows, the tip panel's builder composes it and it paints before the mission tip.
5. When a game menu is open, the frame and the camera do not change from one tick to the next.
6. When a step cannot be composed on the CPU, the list names what the headless frame skips.

## Code

| kind | its one builder | change |
|---|---|---|
| mission frame | `pkg/ui/missionframe.go` missionLayers | reordered; steps quest card, chat entry, game menu; pointer placed last; `frameHost` |
| popup (tip kind) | `ComposeTipPanel` | the QUESTS card (`questCardPresent`, `pkg/ui/messageline.go`) leaves the message picture |
| game menu layer and shadow | `menuShadowPlan` (`pkg/ui/missionmenu.go`) | mission: planned once by `planMenuOverMap`, run by the game menu step in the window and the CPU |
| chat entry | `App.cheatChatPicture` | painted by the chat entry step; `drawCheatChat` removed |
| pointer | `Viewer.drawPointer` | one placed step; `DeferPointer` removed |
| headless window frame | `App.headlessWindowFrame` | runs the list under an open menu; the popup dim is composed |

## Proof

| test | rules |
|---|---|
| `TestMissionLayersNameWhatTheCPUFrameSkips` (extended: the claims' order, each group with its claim) | 1, 2, 3, 6 |
| `TestTheFrameUnderAnOpenGameMenuHoldsAcrossTicks` (new) | 5 |
| `TestBothExecutorsWalkTheMissionLayers` (unchanged) | 1, 3, 6 |
| `TestQuestPanelUsesTipFrame` (card at its own origin; MENU-241, R2-ENGINE-4178 move it out of the message picture) | 2, 4 |
| `TestSessionInnPageListsQuestCardsAndExitTakesTheGivenOne` (reads the card, not the message picture) | 4 |
| `TestTheMapCursorIsComposedOverThePanelsAndOverTheInGameMenu`, `TestMissionMenuBackdropDarkensEveryMissionLayer` | 1, 3 |
| `TestTheDimIsComposedAfterEverythingButThePopup`, `TestMissionCardFitsShortFrameAndKeepsBasePlacement` | 1 |

Release tests at the release: `TestReleaseActivePauseRenderedWorld`, `TestReleaseMessageLineDrawsInstalledPickupText`,
`TestReleaseCheatOrdinaryChatAndNamesUseInstalledAlphabet`, `TestReleaseMissionTipControlsAndTipsMode`,
`TestReleaseSecondGameInnTakenQuestShowsItsTextOnTheMap`, `TestReleaseAClickOutsideTheEscMenuReachesNothing`,
`TestReleasePauseMenuVisitsEveryDestination`, `TestReleaseSecondGameMenuDrawsInstalledArt`, `TestReleaseHeadlessFrame*`,
`TestReleaseDialogueBackdropMissionPlayerRoute`, `TestReleaseSecondGameMultiplayerRoute`.

## Open debt

- Audit row 4, town half: the wide town frame keeps its two menu copies (`paintGameMenuOnWideCanvas`, `headlessFrame`);
  folding them needs a town layer list, an owner decision.
- The unscaled headless request of a mission menu still returns the placed panel alone.
- DIV-6339 to DIV-6342 wait for the runs their rows name. Notes: `review/story1940-paint-layers`.
