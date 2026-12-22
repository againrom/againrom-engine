# Panel shadows darken the scene under them, and the first game's shroud is shaded pixel by pixel

## Result

In the first game, the in-game menu, the Game and Sound Options and the quest objectives now cast their window
shadow onto the darkened map or town under them, as the original does, instead of a flat grey band. The second
game's victory and failure pages cast their shadow onto the scene the same way. In the first game, the edge of the
fog is shaded pixel by pixel with the original's stepped ramp and its 17 darkness steps. The second game's menus
and fog look as before.

Terrain pictures drawn on the processor take the same stepped ramp for their light, one level apart at most.

## Authority

- Owner: «Всецело тратимся на» (divergence closure pass 3); cards s-dc-2725, s-dc-515; plan rows DIV-2725, DIV-515.
- `MENU-ART-014`, `DLG-PANEL-035` (High): the shadow pieces remap the pixels already under them at level 6.
- `R2-ENGINE-1302` (High / Medium): the second game's outcome pages draw the same level 6 shadow pass.
- `TERR-FOG-083` (High): four corner levels; an all-visible cell draws nothing.
- `TERR-FOG-037` (High): the column span and the level ramp divided by the span height, over 32 columns.
  The step of the column's top and bottom levels across the columns is not stated: the plainest reading is built.
- `TERR-FOG-084` (High): 17 table rows, each channel times (16 - L), shifted right by 4.
- `TERR-GEOM-033` (High): the sloped blitter's light ramp, 0x200 a level seeded 0x100, step truncated over the span.
  `TERR-LIGHT-011` (superseded, amended): the flat blitter's row step is a shift by 5. Neither contradicts the ramp.

## Rules

1. In the first game, a menu window's shadow remaps the dimmed scene under the panel at level 6.
2. A notice that keeps a shadow band inside its box remaps the scene under that band at level 6.
3. The second game's menu windows keep the toned shadow in their own picture.
4. In the first game, a shroud pixel's level is the span ramp of its cell's four corner levels.
5. A shrouded pixel keeps (16 - L)/16 of each packed channel; level 0 and all-visible cells are left as they are.
6. The second game's shroud keeps the corner levels interpolated across the two triangles.
7. The processor-drawn terrain light takes the same span ramp; a flat cell's row step rounds down.

## Code

| kind | its one builder | change |
|---|---|---|
| frame shadow | `pkg/ui/widgetframe.go:303` planFrameShadows; `pkg/ui/dialoguebackdrop.go:146` drawShadowPlan | none |
| menu panel composer | `pkg/ui/missionmenu.go:24` frame, `:364` menuWindowFrame; quest and settings pictures | body only |
| menu scene shading | `pkg/ui/missionmenu.go:374` menuShadowPlan; `pkg/ui/app.go:4394`, `:4229`; `headless.go` | shadow after dim |
| game menu data | `pkg/ui/save.go` GameMenuProfile.ShadowInPanel; `pkg/game/gamefiles.go` secondGameMenu | second game |
| notice frame | `pkg/ui/dialog.go:458` noticeBoxFrame, `:398` shadowsOnScene; `pkg/ui/viewer.go:4326` | band decides |
| shroud painter | `pkg/ui/shroud.go:102` drawShroud, `:159` drawShroudTiles, `:173` shroudVertices | shader pass |
| span ramp | `terrain/shade.go:135` InterpSpan, `:124` InterpRow; callers `project.go:618`, `lit.go:53`, `shroud.go:17` | integer |
| shroud table | `pkg/render/backdrop/backdrop.go:36` NewLevel rows 1..16 as `pkg/ui/shroud.go:131` shroudTable | shader reads it |

## Proof

| test | rules |
|---|---|
| `TestPanelShadowsRemapTheSceneUnderThem` | 1, 2, 3 |
| `TestShroudPassDrawsTheSpanRampThroughTheTable` | 4, 5, 6 |
| `TestFogFrontierSubmitsFourIndependentLatticeCorners` (extended) | 4 |
| `TestNativeMissionMenuModRowsFitAndClick` (second-game profile) | 3 |
| `TestInterpRow`, `TestInterpSpan` (extended) | 4, 7 |

Release tests at the release: `TestReleasePauseMenuVisitsEveryDestination`,
`TestReleaseQuestObjectivesAndMainMenuHall`, `TestReleaseGameOptions1186PreferencesAndCheckpoints`,
`TestReleaseOriginalOutcome1097SavedVictoryNativeAndAutomaticTown`, `TestReleaseFogStampAfterColdLoad`,
`TestReleaseMission90CastleMeetsViewTop`.

Rendering only: no hashed state, no SAV field, no random draw moves. Frame cost and the measurement are in the review
notes (`review/story1927-dc-render/RESULT.md`).

## Open debt

- `DIV-515`: a claim on the column's top and bottom level step; a GPU readback of mixed-corner quads.
- `DIV-2725`: a second-game claim on the menu window's shadow.
