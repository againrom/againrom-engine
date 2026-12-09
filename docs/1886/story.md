# A mod's tavern row hands out a mission by key after a talk, on conditions, for a time

## Result

A mod's tavern row can now name its mission by a mission row's key, play a talk of pages with speakers from the
mod's dialogue folder with the reward on the last page, wait on a list of conditions (wins, globals, the chapter,
a companion in the party or met, the hero), and last a number of main missions, after which the talk and a taken,
unwon mission are gone. A row without a town stands in Plagat. First game only.

The taken quest shows on the world map with its title and reward and pays its gold when won; a SAVE and LOAD in
the town keeps it. The campaign graph's hand-out of the quest shows the mission's title and reward. The editor's
towns tools read and write the row's mission key, talk, conditions and lifetime.

## Authority

- Owner: OWNER-RULINGS «Tavern quests»; `DIV-6058`.
- REG-SCN-064: the tavern's talks and missions are the scenario's `InnNPC` and `InnMission` pairs.

## Rules

1. `mission = "<key>"` gives the number of the mod's mission row of that key; an unknown key is refused at its line.
2. `talk` plays the mod's dialogue through the report's page builder; a page without speaker is said by the row's NPC.
3. The mission's `Payment` closes the talk's last page in the world map card's reward line.
4. `when` holds won, global, chapter, companion and hero conditions; `won` and `global` are members of that list.
5. `lasts = N` stands the talk N main missions and keeps a taken mission as long; 0 until won; absent the original's.
6. A row without `town` stands in town 1, Plagat.
7. A taken quest stands on the world map with title and reward and pays its gold when won; SAV gains no field.
8. The graph's hand-out of a mod mission row shows the row's title and the gold the campaign pays for it.
9. The towns tools read and write `talk`, `when`, `lasts` and a mission key; the draft resolves them as the game.
10. A mod's `dialogs/*.toml` files are packed and digested as dialogue files.

## Code

| kind | its one builder | change |
|---|---|---|
| tavern row reader and its table | `pkg/mod/towns.go:310`, `:338`, `:352`, `:376`; one key `:1046`, `:1060` | town default `:305`, writer `:1076` |
| row key and talk resolution | `pkg/mod/kindread.go:195` ResolveTavernRows | also the editor draft, `pkg/game/mapeditorcampaign.go:248` |
| dialogue file reader | `pkg/mod/missions.go:977` readDialogueFolder, `:951` DialoguePages | drafts over it `:1018` ModTalks |
| offer condition test | `pkg/game/innoffers.go:67` innState.holds over `pkg/town/inn.go:108` Conditions | party `pkg/game/taverncatalog.go:91` reads the character registry only through `pkg/game/modmission.go:741` Town.metMember and its party step `:752` partyMember |
| report player | `pkg/game/modreports.go:249` pagesTalk; tavern row `:223` rowTalk | reward line `pkg/ui/worldmap.go:220` |
| campaign records and age | `pkg/game/campaignrecords.go:33` sideLife, `:48` loadMain | lifetime from the row |
| graph hand-outs | `pkg/game/campaigngraph.go:381` layTowns, `:316` quest; box `pkg/ui/mapeditorgraph.go:344` | PaymentLine |
| towns page offer fields | `pkg/game/mapeditormodtowns.go:395`; edit `pkg/game/mapeditorhandout.go:568`, `:598` | MCP rows |

## Proof

| test | rules |
|---|---|
| `TestATavernQuestByKeyTalksOnConditionsAndLasts` | 1, 2, 3, 4, 5, 6, 7, 8 |
| `TestTownsRefuseBrokenTables` (a hero word the list lacks) | 4 |
| `TestCampaignGraphStatesTheModMarksInWords` (the hand-out's title and reward, EN and RU) | 8 |
| `TestReadWriteTownsPage` (key, talk, when, lasts written, read back, saved and loaded) | 9 |
| `TestModsDocListsFixedTree` (`dialogs/*.toml`) | 10 |

Release witness owed: `TestAConditionedTavernTalkWaitsForAWinThroughSaveAndLoad` and a tavern talk on the EN and
RU installs (`TestReleaseModMissionGuestPlaysAndJoins` family) at the release.

## Open debt

- The dialogue tools (`dialogues`, `read_dialogue`, `write_dialogue`, `delete_dialogue`) read and write the open
  map's dialogue folder only; a talk file of `dialogs/` is written outside them. The editor's draft reads that folder.
- Companion and hero conditions have no committed play test; the check counts a `lasts` row as standing from its
  chapter on, so a row that lasts conflicts with a later row of its NPC.
- The towns tools write `town` for a row they add; a row the file wrote without one is written back without one
  (`offerPairs`), which no test covers.
