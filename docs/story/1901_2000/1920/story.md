# One disabled value on answers, plaques and controls

## Result

Every screen of both games looks and refuses presses as before. The connection box still draws Games and Join
disabled and ignores their press. A multiplayer character still sees the three difficulty controls grey, out of
the keyboard cycle and deaf to clicks. The Inn page still draws a plaque that cannot act disabled and refuses it.
Each of these now reads one disabled value the page sets on the answer, plaque or control.

## Authority

- Owner «Все пять по очереди» and the rule that one builder builds every instance from data.
- Architecture audit `arch-audit-114a30fe`, finding and remedy 5 (K-323, widened by story 1913).

## Rules

1. A dialog answer the page sets Disabled draws disabled and its press is refused; the others act.
2. A pre-create control row the page sets Disabled draws grey, holds no point and takes no focus or level.
3. A room page plaque whose target cannot act is Disabled once; its draw and its hit both read that value.
4. A command panel plaque and a stat button keep their Disabled on the button state the push button draws.

## Code

| kind | its one builder | change |
|---|---|---|
| dialog answer | `pkg/ui/dialog.go` dialogAnswer, paintDialog; `widgetnotice.go` step | answers carry Disabled; AnswersOff removed |
| connection boxes | `pkg/ui/connectbox.go` connectionDialog | Games and Join are Disabled answers |
| control row | `pkg/ui/controllayout.go` controlRow | Disabled; hit and holds refuse a Disabled row |
| pre-create controls | `pkg/ui/chargen_page.go` preControlLayout | sets the level rows Disabled; preControlDisabled removed |
| room page plaques | `pkg/game/roompageview.go` finishRoomPage | one PanelButton per plaque, read by the panel and the hit |
| command panel | `pkg/ui/chargen_page.go` generatorCommandPanel | unchanged: panelButton.Disabled since story 1918 |
| push button | `pkg/ui/widgetbutton.go` drawPushButton | unchanged: the one draw of a Disabled answer, plaque or stat button |

What remains a branch, and why:

- The level rows are the rows whose id lies in the level range: preControlLayout already places them from the
  level art, and the setup's DifficultyLocked is the page's input. No query tests the range any more.
- A level control draws by remapDisabled, not drawPushButton: the generator art has no disabled level picture.
- A stat button builds its push button directly; the stat step refuses the press by the stat rule (floor,
  ceiling, cost), which the button's Disabled mirrors. The detailed page has no control rows.
- The town press still treats a None control as no control: it is also what a hotspot miss returns.
- The surface buttons' Enabled, editor and widget Disabled fields lie outside the audited row; not touched.
- No archtest guard: many widgets carry their own Disabled, so no cheap source check states "no second field".

## Proof

| test | rules |
|---|---|
| `TestMultiplayerPageControlsShowTheirStatesAndSounds`, `TestConnectionBoxesLeadFromAcceptToTheMapChoice` | 1, 4 |
| `TestChargenDifficultyDraftInputAndState`, `TestChargenDifficultyArtStates` | 2 |
| `TestRoomPagePlaqueDisabledDrawsAndRefuses`, `TestSessionInnControlsShowTheirPressAndSound` | 3 |
| `TestSecondInnRequestsItsRoomSounds` | 3 |
| `TestDetailedStatTextUsesDecodedPlateBoxes` | 4 |

Release tests the change can reach: `TestReleaseMultiplayerOpensTheCharacterList`,
`TestReleaseSecondGameInnPageIsItsKindsInnScreen`, `TestReleaseSecondInnPatrons`, `TestReleaseSecondInnHireSeatAbout`.
Evidence: the review folder story1920-arch-disabled-state, `RESULT.md`.

## Open debt

- none
