# Two players play one map over the network, one creating the game and one joining it

## Result

Two players on two engines can now play one multiplayer map together over the network. One types an address in the
TCP/IP Settings box, chooses a map with Create and waits; the other types the host's address and presses Join, and
both see the map and both names in the Create or Join Game box. The host's Create starts both on the same map with the
same world; each player moves his own hero and sees the other move. A difference between the two worlds, a lost
connection or the other player leaving ends the game for both with a line naming the reason.

## Authority

- Owner: epic «Игра вдвоём» step 5: network transport, Create and Join screens; «Эпик игра вдвоем доделываем».
- DIV-6516: the engine's own protocol over TCP in place of the original's server and unit updates.
- DIV-5196: the connection boxes; Join and the address now reach the network game.
- Q28, moved by the owner: no server loads a file; each engine sends its file and refuses one over 65,535 bytes.
- Q29: the flag bit changes nothing here: the file always travels and both engines build the party from it.
- Q33: lockstep sends no unit updates; both engines hold every field, and cards follow DIV-2080 and DIV-6435.
- Q34: the original leaves a monster's maximum health out of its update for a non-owner; lockstep sends no unit
  update, so both engines hold every unit's health and maximum and show them in full.

## Rules

1. A network game carries the one turn packet over TCP behind the turn transport; a turn waits for the other's packet.
2. With an address, Create hosts after the map choice and Join joins it; a blank address plays alone as before.
3. The lobby box lists the host's map under Games and both names, host first, under Players; only the host starts.
4. Both engines build the host's map from the host's random session and both character files; the worlds are equal.
5. The host's party takes slot 1 and the joined party slot 2, both human, each with its own player's game options.
6. Each player commands his own hero; the other hero's moves and its health and maximum show on both screens.
7. A digest mismatch, a lost connection or a leave ends the session on both with a message line naming it.
8. A character file over 65,535 bytes is refused when sent and when read; a frame over 1 MiB is refused.
9. Single-player play, saves and hashes do not change.

## Code

| kind | its one builder | change |
|---|---|---|
| turn packet and transport | `TurnPacket`, `TurnTransport` in `pkg/game/lockstep.go` | session start and end in the packet; `Err`, `Close`; TCP transport in `nettransport.go` |
| turn schedule | `turnSchedule` in `pkg/game/lockstep.go` | ends on a peer's end packet, a digest mismatch or a closed transport |
| multiplayer screen | `connectionDialog` in `pkg/ui/connectbox.go`, `Dialog` in `pkg/ui/dialog.go` | Join active with an address; the lobby stage; rows of the second list |
| session start | `newMapSession`, `sessionOpener` in `pkg/game/mapsession.go`, `sessionEntry` | network seat: both parties, slot 2 seated, host's random session |
| party placement | `startMission` in `pkg/mapload/start.go` | a member's `Owner` slot, zero the single-player slot |
| message line | `PostEngineMessage` and `SetEngineNotice` in `pkg/ui` | the end line and a notice whose answer shows the character list |

## Proof

| test | rules |
|---|---|
| `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP` | 1, 2, 3, 4, 5, 6, 7 |
| `TestLockstepReportsFirstDivergedTurn` (loopback and TCP: digest, leave, lost, frame bounds) | 1, 7, 8 |
| `TestLockstepTwoLoopbackPlayersStayHashEqual`, the existing `pkg/game` Session and Character tests | 4, 9 |
| `TestCharacterRowEntersAMultiplayerMapWithTheStoredCharacter`, `TestConnectionBoxesLeadFromAcceptToTheMapChoice` | 2, 9 |

Release tests at the release: `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP`.

## Open debt

- Both parties land on the map's one drop cell; per-player start cells wait for a claim (DIV-6516).
- Two players only; each slot takes the game options of its own player, and the host's smooth regeneration holds.
- End quest's four buttons and the Select map screen with size, level, chat and players: PROGRESS.md of the review.
