# Moving an added mission on the campaign graph

## Result

A modder can place a numbered map between two missions and see where the heroes go next.
Dragging an added mission changes its place. The same choice is available in a list.
Removing the mission closes the gap and leaves the map available to add again.

## Authority

- Owner: «я хочу чтоб граф стал таким 10 -> 11 -> 20».

## Rules

1. Place joins the old neighbours and inserts the mission after the chosen mission or at a town building.
2. A drop uses a mission or offer arrow as the place. Click selects. Dragging empty space pans the graph.
3. Prefer a lawful map filename number, then the current number, then the first free one. Explain an invalid number.
4. Refuse a move behind the mission's own added successor or one that would require renumbering a dependent chain.
5. Remove joins the neighbours, drops the offer and keeps the map and its pages. Installed missions stay fixed.
6. Selecting a mission shows labelled incoming and outgoing choices and both arrow actions.
7. Offer unused numbered maps that replace nothing. Prefill their map and closest preceding mission in the same chapter.
8. A change and its references occupy one Undo step. A refusal preserves the draft.
9. Saving and reopening admits the same links. Winning each mission takes the party to the next.

## Code

| kind | its one builder | change |
|---|---|---|
| campaign placement | `placeMission` | Add map, loose-file offer, Place, drag, number and removal edit one draft and call `missionDraft` for admission |
| mission number | `freeMissionNumber` | the filename and current number compete only within the predecessor and successor bounds |
| mission references | `missionReferences` | change automatic links, guest after, town opens-after and mission lists, offer targets and won conditions |
| mission text | `moveGraphText` | move battle/mN/ and missionN.txt pages and the tavern, shop and school files selected by `moveOfferTalk` in each language |
| orphan map | `MissionData.ListedWithOffers` | the warning and graph action share the install counterpart test and current mission rows |
| campaign fields | `campaignFields` | existing choices, number input and removal confirmation for campaign and guest rows |
| canvas drop | `popupSpec.dropAt` | existing carry marks mission boxes and arrow segments and selects the same Place as the list |
| mod project | `changeWorkspace` | references and both neighbours are admitted together, then saved by the project writers |

Map paths and title and briefing keys stay with the map. Town bank slot conditions retain their slot numbers.
A recognised explicit mission target in scenario JSON or a script refuses the edit with the file's name.
A shared talk section or conflicting destination text also names the file. Earlier saves keep their mission numbers.

## Proof

| test | rules |
|---|---|
| `TestGraphMoveSavesAndPlaysNumberedMaps`, `TestGraphDraftPlaceAndNumberedMaps` | 1, 3, 4, 5, 7, 8, 9 |
| `TestGraphTownPlacementMovesTalkAndRemovesOffer` | 1, 5, 8 |
| `TestGraphNumberFollowsFileThenPlace` | 3 |
| `TestGraphMissionReferencesKeepMeanings` | 3, 8 |
| `TestGraphFileOffersFollowDraftRows` | 7 |
| `TestGraphCarryPlacesMissionOnBoxAndArrow` | 2 |
| `TestGraphLinkRowsFitSelectedMission` | 6 |
| `TestCampaignGraphSelectedMissionLinks`, `TestCampaignGraphSelectedLooseMapGuest` | 1, 6 |
| `TestGraphDraftBuildingAndOfferPlaces`, `TestGraphDraftOfferText` | 1, 3, 5 |
| `TestGraphDraftMissionsPageEditsLinks`, `TestGraphDraftRemoveKeepsMissionText` | 3, 5 |
| `TestGraphDraftScenarioAndScriptTargets`, `TestGraphDraftSecondProfileIncoming` | 3, 6 |

Release tests at the release: none.

## Open debt

- none.
