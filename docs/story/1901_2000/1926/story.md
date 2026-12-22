# A first-game map pickup puts the sack's items where the hero's pack strip stands

## Result

In the first game, a sack picked up with the pickup cursor now goes into the hero's pack at the first cell the pack
strip shows, as the original does, instead of at the place the pack last used. With the strip not scrolled that is
the front of the pack. Later items the pack takes go to the same place until something else moves it. A save made
while the hero walks to the sack keeps that place. The second game does not change.

## Authority

- Owner: «Всецело тратимся на» (divergence closure pass 3); card s-dc-1248; plan rows DIV-830, DIV-338.
- `ITEM-PICK-016`, `ITEM-CMD-007` (High): order `0x21` writes `cmd+0x0e` into the pack's `+0x1c` before the walk.
- `ITEM-246` (High / Medium inference): `cmd+0x0e` is the unit's pack scroll base, 0 until scrolled.
- `ITEM-248` (High): the index stays; each unit merges into an equal stack, else goes before that element.
- `SESS-072`, `SESS-073`, `SESS-074` (High / Unknown order), `SESS-MAP-010`: `DIV-1248` narrowed, not built. The
  registration writes the session already published, before the new map's zeroed session; no claim sends message 96
  in a single-player mission.
- `AI-SPELLGUARD-289`, `AI-CURSOR-229`: 14 of 24 flags nonzero, values not listed; `DIV-830` narrowed, not built.
- `DIV-338`: built; the per-unit scroll of a unit the bar does not show remains.

## Rules

1. In the first game, a map pickup order sets the unit's pack insert index before the walk.
2. That index is the bar's scroll when the bar shows the unit's pack, and 0 for any other unit.
3. The take merges each item into an equal stack, else puts it before the element at the index, else at the end.
4. The index stays after the take, and a save during the walk keeps it.
5. The second game's map pickup order leaves the pack insert index as it was.

## Code

| kind | its one builder | change |
|---|---|---|
| pickup order | `pkg/sim/sackpickup.go:63` OrderSackPickup, `:77` OrderMapPickup; `pkg/sim/command.go:67` | carries the index |
| pickup order arm | `pkg/sim/step.go:647` KindPickUp arm | stores the index before the walk |
| pack insert | `pkg/sim/actorload.go:192` addCarried, `:254` storeInsertIndex | load and bound container |
| game rule | `pkg/sim/gameprofile.go:147` pickupKeepsIndex | second game leaves the index |
| client pack scroll | `pkg/ui/inventory.go:794` PackScrollBase; `pkg/game/world.go:3874` orderPickup | the bar's scroll |
| SAV pack index | `pkg/game/savcurrentitems.go:280` Inventory1C; `pkg/sim/actorloadbinary.go:44` | existing field, no new one |
| relation matrix | `pkg/mapload/fromalm.go:757` relationFrom; `pkg/sim/relations.go:271` Hostile | unchanged (narrowed) |
| book target | `pkg/ui/castcursor.go:40` castCursorAt; `pkg/game/world.go:3765` attackOrCast | unchanged (narrowed) |

The pending pickup needs no slot field: the order stores the index into the pack at once, and the SAV already writes
the pack's insert index. An older save's pending pickup carries no index and leaves the pack's index as it was.

## Proof

| test | rules |
|---|---|
| `TestAMapPickupStoresThePackIndexBeforeTheWalk` | 1, 3, 4, 5 |
| `TestThePackBarsHitTestNamesTheElementUnderTheCursor` (extended) | 2 |
| `TestSackPickupRecord` (second-game hashes repinned after the tick count of story 1925) | 5 |

Release tests at the release: `TestReleaseBoughtSpearJoinsTheLootedSpears`, `TestReleaseSackBowsJoinTheRestoredCell`,
`TestReleaseEquallyEnchantedStavesShareOneCell`, `TestReleaseMessageLineDrawsInstalledPickupText`,
`TestReleaseMapEditorStructuresAndSacksPlayAsModMission`, `TestReleaseAPickupWhoseSackWentCompletesAfterColdLoad`.

Replays and the world hash: a recorded stream keeps its meaning, since a pickup order without the index stores
nothing. A first-game World whose map pickup order meets a present pack changes its hash from that order on.

## Open debt

- `DIV-338`: a per-unit pack scroll in the client.
- `DIV-830`: a claim listing the 24 book target flags.
- `DIV-1248`: an original SAVE at a mission start read at row 0 and column 0 (`DIV-5383`).
