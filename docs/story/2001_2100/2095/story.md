# An Inn on a first-game network map has its page

## Result

When a mod places an Inn on a first-game network map, the hero who enters now sees a page.
It lists the quests on offer, shows the chosen quest's line, and later lists the reward to choose from.
The page is made of the first game's own tavern pictures, with words in English or Russian.
The map runs on under it, and the other player's screen does not change.
Before, the hero was put back on the map at once.

## Authority

- Owner, multiplayer parity remainder: a first-game map has an Inn only where its author placed one, drawn as our own page from first-game pictures.
- DIV-5312: the first game's session Shop and Inn, restated: the page is built.
- DIV-7241: portraits in place of the quest kind pictures, and the engine's words for the lines the first game lacks.
- DIV-7242: a first-game campaign map's Inn has no page.
- `R2-ENGINE-3731`, `R2-ENGINE-1912`, `R2-ENGINE-3855`: Get, giving a quest back and the reward list of the second game's page.
- `SHOP-203`, `DAT-BLD-005`: a first-game campaign mission opens no page; its table has no Inn kind.

## Rules

1. When a hero enters an Inn of a first-game session map, his player sees the Inn page; the map runs on and the other player sees no page.
2. When the player presses Get on a card and leaves, both worlds hold the same quest; pressed on the held quest, Get gives it back; the reward is chosen and paid the same way.
3. When a picture of the page is missing from the install, the page opens without that picture.
4. When a card has no picture of its kind, it shows its target's portrait, the parcel, or the visitor's figure.
5. When the install's text has no line for the page, the engine's word stands there, in the install's language; in the second game this is the message of a taken reward.
6. When the Inn is on a first-game campaign map or in a town, nothing changes.

## Code

| kind | its one builder | change |
|---|---|---|
| room page of a mission | `OpenMissionShop` in `pkg/game/missionshop.go` | a game's `visitRule` may name the Inn's own description |
| description of the page | `mapInnOf` in `pkg/game/mapinn.go` | the second game's Inn room over the first game's tavern art |
| quest card | `questCards` in `pkg/game/innquestpage.go` | the seat picture of a page without kind pictures |
| Inn offers and session command | `questSeatList`, `chooseInn` | unchanged, used by both games |
| words of an install | `InstallWords.Words` in `pkg/game/installtext.go` | fills the Inn rows the install lacks |

## Proof

| test | rules |
|---|---|
| `TestFirstGameNetworkInnGivesAQuestAndPaysItOnItsPage` | 1, 2, 3 |
| `TestFirstGameMapInnHasItsOwnPicturesAndWords` | 3, 4, 5, 6 |

## Open debt

- No test enters an Inn on a first-game campaign map; the second test holds only the town's part of rule 6.
- The page is not checked against a lawful install's pictures; no release test covers it.
- The caption of an ally reward reads main text row 358, one past the table, so it is empty in both games.
