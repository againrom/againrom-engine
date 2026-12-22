# Select map to play with size, level, players, chat, computer icon, and network Change Map

## Result

In a two-player network game, End quest from the in-game menu shows Change Map, Exit to Main Menu, Exit to Windows,
and Return to Game. Change Map moves both players to Select map to play over the same connection, showing Map name,
Size, and Level, dimming unplayable maps, and marking the host's current map with a computer icon. Below the map list
sit a Chat box with an input line and a Players list in slot order with the local player highlighted. Chat travels
between both engines outside the world digest, the joiner follows the host's choice, and host Ok starts the new map.

## Authority

- Owner screenshots of the English second game in multiplayer and direction: «не забудь про size, level, players, chat
  и иконку компьютера» (epic `n-mp-two-net`).
- `MENU-067`, `TEXT-083`: map list Size subtracts the 16-tile border from header width and height.
- `R2-ENGINE-1842`, `R2-ENGINE-1845`, `R2-ENGINE-2635`: multiplayer map list filter, level field, and level bounds.
- `DIV-5197`: localized engine words in `pkg/words/text/{en,ru}/strings.toml` where no install text row is claimed.
- `DIV-6516`: two-player TCP lockstep protocol carrying session control frames in one packet kind.
- `DIV-6526`: computer icon on the host's current map row; original meaning and sprite source are unread.

## Rules

1. End quest in a network game lists Change Map, Exit to Main Menu, Exit to Windows, and Return to Game.
2. Map list rows show Map name, Size (header dimensions minus the 16-tile border), and localized Level words.
3. A map outside the joined characters' intersected level bounds is drawn greyed and cannot be chosen.
4. Players list shows joined players in slot order with the local player highlighted; single player shows local only.
5. Chat lines typed in the input box travel over the existing transport with sender names, bounded and outside digests.
6. A computer icon stands at the left of the host's current map row and nowhere else.
7. Change Map brings both engines to Select map to play; the joiner mirrors the host's choice and only the host starts.
8. Ok on the host starts the chosen map on both engines through the existing session start with equal world digests.
9. Exit to Main Menu and Exit to Windows end the session for this player and send left; Return to Game closes the menu.
10. The first game's Select map page is unchanged: no Size, Level, Chat, Players or icon; its title and Ok rule stay.
11. The second game's page reads "Select map to play"; its extras come from `MultiplayerMapRule.Extras`.
12. A failed or refused connection closes without a leave frame, so a lobby shows the lost-connection line.

## Code

| kind | its one builder | change |
|---|---|---|
| multiplayer map choice screen | `mapChoicePage` (`pkg/ui/mapchoice.go`), `mapListRole` (`pkg/ui/listrole.go`) | 3-column headers, host icon, Chat box + input, Players list, network Change Map sync |
| list widget | `listBox`, `drawListBox` (`pkg/ui/widgetscroll.go`) | `NoSelect` chat mode and column-0 icon alignment with multi-column rows |
| map choice rows | `MultiplayerMapItems` (`pkg/game/maplist.go`), `mapChoiceWords` (`pkg/game/mapchoice.go`) | tab-separated name, size (`w-16 x h-16`), and localized level words |
| transport and packet | `TurnPacket`, `TurnTransport` (`pkg/game/lockstep.go`), `netTransport` (`pkg/game/nettransport.go`) | bounded `NetChat`, packet `Gen`, `SessionChangeMap`, and next-gen turn preservation |
| network session lifecycle | `netSeat`, `netGame`, `sessionOpener` (`pkg/game/netsession.go`, `pkg/game/mapsession.go`) | `changeMap` keeps TCP open at `gen+1`, intersects peer bounds, syncs choice and chat |
| game menu End quest | `endQuestRows` (`pkg/ui/menupages.go`), `applyGameMenuAction` (`pkg/ui/save.go`) | `Change Map` routes network sessions to `changeSessionMap`; single player unchanged |

## Proof

| test | rules |
|---|---|
| `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP` (`pkg/game/netplay_release_test.go`) | 1, 2, 4, 5, 6, 7, 8 |
| `TestMapChoiceSelectOkAndCancel` (`pkg/ui/mapchoice_test.go`) | 2, 3, 4, 5, 6, 7 |
| `TestMultiplayerMapChoiceListsSecondGameWithLevelAndCountsBadFiles`, `TestMultiplayerMapChoiceWordsFollowInstallLanguage` | 2, 3 |
| `TestLockstepReportsFirstDivergedTurn` (`pkg/game/lockstep_test.go`) | 5, 7, 9 |
| `TestReleaseSecondGameMultiplayerMapChoiceCountsInstalledMaps` (`pkg/game/mapchoice_release_test.go`) | 2 |
| `TestMultiplayerMapChoiceFiltersFirstGameAndCountsBadFiles`, `TestMapChoiceDrawsEachCaptionAtItsOwnButton` | 10 |
| `TestMultiplayerMapChoiceWordsFollowInstallLanguage` | 11 |
| `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP` (`pkg/game/netplay_release_test.go`) | 12 |

Release tests at the release: `TestReleaseTwoEnginesPlayAnInstalledMapOverTCP`,
`TestReleaseSecondGameMultiplayerMapChoiceCountsInstalledMaps`.

## Open debt

- The original's meaning and installed graphic for the Select map to play computer icon remain unread (`DIV-6526`).
- The computer icon is a hand-drawn 12x11 bitmap (`mapChoiceHostIcon`), not the original's sprite (`DIV-6526`).
- Level words (`Easy`, `Medium`, `Hard`, `Horror!` / RU) stay in `pkg/words` until a claim reads their install rows;
  levels 1..4 rest on `R2-ENGINE-1842`. The Russian page title repeats the existing Russian title; no claim gives the
  original's.
