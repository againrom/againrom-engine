# The local player is a value and the sim asks which owners are human

## Result

A single-player game plays exactly as before. Every rule that asks whether an owner is the human player now asks the
world's own set of human player slots rather than the one slot the local game used to assume, so two machines in
lockstep can run the same simulation. The local player's slot is one value held by the open map screen, and every
single-player start sets it to the slot the party takes. Saves and the world hash are unchanged.

## Authority

- Owner: «Да, ставь» to the epic «Игра вдвоём»: the sim asks the world which owners are human.

## Rules

1. A rule asking whether an owner is human asks the world's set; in a single-player game the set is only the party slot.
2. The human-owner set holds every slot the current Player participant words mark human, plus the single-player slot.
3. A pickup's purse credit and its collect-key taker use the acting unit's owner slot.
4. The front end reads fog, selection, pages, purse and commands through one local-slot value on the open map screen.
5. Every single-player map start sets that value to the party's roster slot; no second local-slot constant exists.
6. Single-player play, SAV bytes and world hash stay unchanged; the human set and local slot are not saved or hashed.

## Code

| kind | its one builder | change |
|---|---|---|
| sim human-owner test | `World.HumanOwner` in `pkg/sim/playerparticipants.go` | set-backed method; engagement, group, order, movement, pickup, spell and diary rules ask it |
| pickup purse credit and collect taker | `pickUpSack` and `collectTaker` in `pkg/sim/sackpickup.go` | taker owner slot and human-owner test |
| human actor item publication | `publishHumanActorItems` in `pkg/sim/itempublication.go` | act on the actor's human owner slot |
| local player slot | `mapWorld` `localSlot` set once in `newMapWorldWith`, `pkg/game/world.go` | fog, selection, pages, purse, chat, options and orders read the one value |
| slot lookup helpers | `missionLocalSlot` in `pkg/game/mapsession.go`, `CampaignSession.localSlot` in `campaignsession.go` | the live map's local slot, or `SelfSlot` with no live map |

## Proof

| test | rules |
|---|---|
| `TestHumanOwnerSetFollowsParticipantsAndStaysOutOfTheWorldForm` | 1, 2, 6 |
| `TestPickUpSackCreditsAndReportsTheTakersOwner` | 3 |
| `TestTheFrontEndIsToldWhichSlotThePlayerHolds` | 4, 5 |
| the existing `pkg/game` Shop, Inn, Pickup, Sack, Mission, Fog, Save, Load and Hash tests | 4, 5, 6 |
| `TestSecondGameActivityKeepsForceProximityAndDamageBranches`, `TestComputerMageSelfShield` | 1, 2 |

Release tests at the release: none.

## Open debt

- `sim.SelfSlot` stays at single-player start and load in `pkg/mapload/start.go`, `carry.go` and `siegehire.go`.
- `missionentry.go` seats the local human; `newMapWorldWith` sets the local slot; `worldcarriers.go` seats the purse.
- `nativecityplayer.go`, `savactorproject.go` and `mapcheck.go` read the single-player party slot.
- `World.HumanOwner` and `syncHumanSlots` keep `SelfSlot` as the single-player default set.
- `slotControl` keeps its legacy `SelfSlot` fallback for a missing or ambiguous participant slot (DIV-1569).
- `missionLocalSlot` and `CampaignSession.localSlot` fall back to `SelfSlot` with no live map.
- The Party Heroes group resolves the main heroes a human player owns; per-player parties wait for a later story.
- No divergence row: ROM1 behaviour and single-player hashes are unchanged (DIV-6452 to DIV-6456 unused).
- The `pkg/sim` spell-effect witness still builds its target actors on `SelfSlot`.
