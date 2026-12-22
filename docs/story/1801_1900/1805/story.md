# Second-game inn talks on the Towns page and the campaign graph

## Result

A modder can add an inn talk, change its words or switch it off in the second game.
A talk can open once the player reaches a chapter and has won every mission the modder lists.
The town keeps those conditions after a save and load.
The campaign graph shows which inn visitor offers each mission and lets the modder edit the offer.

## Authority

- Owner: give the second-game editor the first game's Towns page and graph controls for inn rows.
- DIV-5434 extends the first game's mod conditions to second-game inn rows.
- R2-ENGINE-216 identifies fixed stage and bank checks on the original stage-30 inn rows.

## Rules

1. A row with a chapter floor appears from that chapter onward after every named win, including after a town reload.
2. The Towns page lists inn talks, edits their words, adds talks and switches off an installed talk.
3. Editing one talk preserves other sections of the town text and other parts of the same talk.
4. Selecting a graph hand-out edits its row in one undo step. Saving and reopening restores its conditions.
5. Only a mission talk links to a mission. Each talk keeps its own topic even when two talks share a visitor.

## Code

| kind | its one builder | change |
|---|---|---|
| offer and admission | `town.OfferRow`, `innState.admits` | read wins and stage from the town bank |
| row tables | `mod.ParseTowns`, `offerTables`, `writeRows` | the inn accepts a floor and a won list |
| talk text | `mod.EditTalkText`, `TalkBody` | edit the first part in its section of the town text |
| offer check | `offerRules.check` through `missionDraft` | check named wins against the world map |
| Towns page | `workspaceScopeRows`, `townsFields` | edit rows by topic and visitor |
| campaign graph | `campaignGraphOf`, scope `handout` | select inn talks by row key |
| project edits | `changeWorkspace`, `putHandout` | share row edits and project history across both pages |

## Proof

| test | rules |
|---|---|
| `TestInnConditionsThroughTownSave` | 1 |
| `TestInnTownsPageEditsTalkAndSwitchesOff` | 2, 3 |
| `TestTalkEditPreservesParts` | 3 |
| `TestInnGraphEditsHandoutAndReopens` | 4 |
| `TestInnGraphDistinguishesTopics` | 5 |

Release tests at the release: the existing town and graph witnesses on English and Russian installs.

## Open debt

- The Towns workbench backlog still includes per-language town names and adding towns.
