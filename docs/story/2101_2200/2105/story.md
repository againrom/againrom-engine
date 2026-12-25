# Return to your units after a broken connection

## Result

In either game a guest who loses the connection can rejoin with the same character.
The host plays on and sees a line at the loss and another at the return.
The guest's units keep fighting for about five minutes at normal speed.
A guest who returns in time takes them back where they are, with their current health, orders, experience and gear.
If the hero falls, his gear stays in his sack even if the guest enters this map after the wait.

## Authority

- Owner gives the extra time only for a lost line and the old place to the same character in both games.
- `SESSION-388` gives 300 full ticks and an exact name and two words (High). Continuing orders are Medium.
- `SESSION-377`, `SESS-102`, `SESS-248` give the conditional file write at loss and lock removal at the pass.
- `R2-ENGINE-5992`, `R2-ENGINE-6142` confirm the 300 for Winsock. The latter includes menu exit there.
- `R2-ENGINE-3083`, `R2-SESSION-671` give phase 12 and a conditional hero write before removal.
- `R2-ENGINE-5905` takes the player's unit list including companions. Dead bodies on the corpse list stay.
- `SESSION-364`, `R2-ENGINE-6263` give rows 206 to 209 for five seconds, including the guest's welcome.
- `R2-ENGINE-1868`, `R2-ENGINE-5075`, `R2-ENGINE-5559` put the sack before the write. Return leaves gold alone (Medium).
- `R2-ENGINE-1842` checks level after a player search. Its matching rule is unknown.
- Owner waives the level test for a return and frees dialogue choices and team readiness on loss.
- `R2-ENGINE-5992` reports refusal on return (Medium). The second game's return here follows owner direction.

## Rules

1. Only loss adds 300 full ticks. Dismissal cancels the wait. Menu exit, Church and map end give no extra time.
2. The same name and character reclaim the seat even after outgrowing the map. Another name sees a full game.
3. The host and team readiness proceed without the guest. The first eligible removal pass frees the place.
4. A fallen hero waits for Space. Even on later entry to this map his gear stays dropped and he keeps his gold.
5. Companions stay. Visits end and settled deals stand. Open choices become free and stay free on return.
6. The host reads one line at loss and one on return. The installed welcome addresses the returning guest.
7. Name and build checks stand. Read-only settings allow entry. Network maps still have no SAVE.

## Code

| kind | its one builder | change |
|---|---|---|
| leave | `disconnect`, `putOut`, `takeReadyTurn`, `LeaveSession`, `markLeave`, `leavePass` | loss sets the return bit, dismissal shortens the deadline and `ClearSeat` cancels a loss |
| player input | `freeDialogues`, `checkPlayer`, `markReady`, `layReadyRunes` | skip absent players |
| building visit | `applyStructureUse`, `leaveBuilding` | send visitors out and return the shop table |
| character | `settleHeroFall`, `sessionState`, `writeSession`, `writeLeaver`, `characterAgain` | keep the fallen guest's state by identity on this map and follow file changes locally |
| start | `newNetGame`, `SessionStart.unlike` | send the guest identity and include protocol /2 in the build check |
| profile | `PersistenceContext.netIdentity`, `OptionsStore` | keep the identity with the file digest |
| running entry | `pollDoor`, `takeGuest`, `enterGuest`, `admit`, `refuseLevel` | the running host checks fresh entries before admission and sends the return flag with the world |
| notice | `postNameLine`, viewer messages | use the installed return line with a translated fallback |

`SessionStart.Identity` packs two random 32-bit words. Local file numbers can coincide across machines.
The profile binds the pair to the game, file stem and exact document digest and keeps it through session writes.
Another profile with the same name gets a different pair. A copied profile can present the same pair.
The open list keeps the pair in memory if settings cannot be written. The guest writes on answering the loss notice.

## Proof

| test | rules |
|---|---|
| `TestBrokenLineReturnsTheStandingParty` | 1, 2, 3, 5, 6 |
| `TestLostLineExpiresAtTheFirstPassAfterThreeHundredFullTicks` | 1, 3, 4 |
| `TestAPlayerEntersAndReentersARunningMap` | 1, 3, 4 |
| `TestOnePlayerLeavesAndTheOthersPlayOn` | 1, 3 |
| `TestEachEndOfANetworkGameOpensItsPage` | 1, 4 |
| `TestTheHostDisconnectsAPlayer` | 1 |
| `TestARunningMapRefusesAnotherBuildAndAThirdPlayer` | 2, 7 |
| `TestADialogueIsAnsweredByThePlayerWhoseUnitRaisedIt` | 5 |
| `TestFallenCharacterReentersWithoutHisThings` | 5 |

Release tests at the release include `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP`.

## Open debt

- Only the guest can update his file. Another game can still load the old gear (DIV-6912, DIV-7405).
- Confirm the second game's return in the pinned claims (DIV-7252) and interrupted trade handling (DIV-7406).
