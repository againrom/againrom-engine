# One disabled value for every control

## Result

Nothing changes for a player: the town, inn and tavern pages, the Save and Load pages, the first game's save page and
the character page look, refuse presses and sound as before in both games. In the code a control that cannot act
carries one disabled value, and the painter and the press read it. A fix to disabled controls reaches every page.

## Authority

- Owner: «Все пять по очереди»; this is the third of the five. One builder per kind, data in.
- Audit `pipeline/reviews/arch-audit-7c2805af.md`, the disabled-state row and recommendation 3.

## Rules

1. A composed room page's plaque is drawn disabled and takes no press exactly when its control's value is Disabled.
2. A list page's control with nothing to act on has one disabled value; its release acts on nothing.
3. A disabled control that must look live has the value `live`: drawn enabled, it takes its press, acts on nothing.
4. No page code refuses a press by control kind, and the list page state has no second refusal flag.
5. Town, inn, Save, Load, first save page and character page look and sound as before in both games.

## Code

| kind | its one builder | change |
|---|---|---|
| room page control | `pkg/game/secondtown.go:557` controls, field `ui.RoomControl.Disabled` (`pkg/ui/roomframe.go:13`) | value set from the inn rule's `acts` answer |
| room plaque paint | `pkg/game/roompageview.go:393` finishRoomPage | reads `target.Disabled` for look and hit |
| room page press | `pkg/game/secondtown.go:393` TownSquarePress | holds only a target that is not Disabled; no kind test |
| list page control state | `pkg/ui/save_dialog.go:192` controlState `{disabled, live}`, table `blockedStates` :205 | `inert` is the pair `disabled`+`live` |
| list page step | `pkg/ui/load_window.go:480` | activates when the control is not `disabled` |

Character plaques express "look live while refusing" as `live`: the painter draws a disabled control disabled only
when it is not `live`, and the step takes a press on any control that is not drawn disabled. The refusal itself is
`disabled`, read in one place per step. What remains: the page's `blocked` rule picks `disabled` or `disabled+live`
for its controls, a value of the page, not a refusal path. The release dispatch on `TownSquareControlKind` in the
host (`pkg/ui/app.go:3079`) chooses what an enabled control does; it refuses nothing.

## Proof

| test | rules |
|---|---|
| `TestRoomPagePlaqueDisabledDrawsAndRefuses` (extended: a third control that names an action, Disabled as data) | 1, 5 |
| `TestListPageAddedAsDataPaintsAndStepsThroughTheOnePath` (both blocked rules) | 2, 3, 5 |
| `TestNoPageRefusesAPressByControlKind` (new, `internal/archtest`) | 4 |

Release tests at the release: `TestReleaseInnRegistrationSAVAndNextAction`, `TestReleasePlaqueButtonCensus`,
`TestReleaseModJoinWaitsForTheTavernTalk`, `TestReleaseMultiplayerOpensTheCharacterList`,
`TestReleaseSaveDialog1173TownPairOverwriteAndRefusal`, `TestReleaseSecondGameSavePageWritesSlotsAndLoadPageLoadsThem`.

## Open debt

- none
