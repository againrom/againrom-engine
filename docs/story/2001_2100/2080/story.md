# The Campaign graph links missions by the starting hero

## Result

A modder works on the Campaign graph with a mission whose next one depends on the starting hero as with any other.
Each hero's arrow is a line of its own with the hero's name on it. A new arrow asks for whom it holds. A mission can be
put on one hero's line, moved to another's or removed, and each line closes on its own. The mod file keeps its form,
and an arrow for every hero is still one number. This is the first game's campaign; the second game has no such arrows.

## Authority

- Owner: the canvas links, unlinks and moves such a mission as any other; a new link asks for all or one hero.
- The `AutoGetMission` list and its checks, which the mod reader runs for every hero (story 2030).
- Second game: no claim of a mission's own next mission was found; its towns hand missions out from the scenario bank.
- `DIV-7105`: what an arrow taken from one hero leaves him.

## Rules

1. When a mission's list leads the heroes to different missions, the graph draws one line a mission, with the heroes.
2. When an arrow is drawn, the editor asks for whom: all, one of the four heroes, a class or a sex.
3. When an arrow is drawn for some heroes, the other heroes' arrows stay.
4. When every hero is led to one mission, the file holds one number, or nothing where that is the install's route.
5. When a mission has several arrows, taking one away asks whose; all takes every one.
6. When one hero's arrow is taken away, he takes the one mission the others are led to.
7. When an edit would leave one hero without a next mission beside another who has one, it is refused in words.
8. When a mission is dropped on a hero's line or placed on it, it stands on that line only.
9. When a mission is removed or moved, each hero's line through it closes on its own.
10. When an edit leaves an added mission unreachable, the mod reader refuses it, as before.
11. The tools `link_missions`, `move_mission` and `place_mission` take the heroes; `mod_missions` lists the links.
12. When none of the chosen heroes plays a mission, an arrow from it and a place after it are refused in words.
13. When a removed or moved mission is the last of one hero's line, the refusal says to link it to a next one first.
14. When the place chosen is the one the mission has, nothing changes and nothing is refused.

## Code

| kind | its one builder | change |
|---|---|---|
| campaign graph | `pkg/game/campaigngraph.go` campaignGraphOf | the win is followed as each hero plays it |
| graph edit of a mission's place | `pkg/game/mapeditorgraphplace.go` placeMission | a line a hero |
| link a row states | `pkg/game/mapeditorgraphheroes.go` statedLinks | new; number, -1, nothing or list |
| list from a table of heroes | `pkg/mod/missions.go` HeroLinks | new; beside the list's reader |
| question of a button | `pkg/ui/mapeditorprompts.go` promptModChoice row | asked by the arrow buttons too |
| choice of heroes | `pkg/ui/mapeditormessage.go` LinkHeroesField | new; read by the question and the Add map form |

## Proof

| test | rules |
|---|---|
| `TestCampaignGraphEditsEachHerosLink` | 1, 3, 4, 6, 7, 8, 9, 10, 12, 13, 14 |
| `TestGraphHeroArrowsAreEditedOnTheirOwn` | 5, 8 |
| `TestCampaignGraphCanvasEditsUseWorkspaceFields` | 2 |
| `TestMoveAndLinkMissionChangeTheGraphRead` | 11 |

Release tests at the release: none.

## Open debt

- The list form cannot say that one hero goes to the town while another goes on; it waits for an owner decision.
- A mission a town hands out that leads the heroes apart is not removed or moved until it has one next mission.
