# The Inn page's quest board is data of its row

## Result

Nothing changes for a player: both games' Inn pages look, sound and act as before. In the code the quest board of the
session Inn page, its award captions and its reward list's width, are one value of the Inn row, read by the one page
builder, so a new Inn kind or a mod's Inn with a board is added as a row.

## Authority

- Owner: «Все пять по очереди»; this is the fifth of the five. The rule is one builder per kind, data in.
- Audit `pipeline/reviews/arch-audit-7c2805af.md`, row K-039 and recommendation 5.

## Rules

1. When an Inn row has a board, the page is the quest card page; a row without one is not.
2. When the board lists a reward, the plaque captions and the grid width are the row's values.
3. When code outside `questPage`, `pageRoom` and `questListButton` reads a row's board, the archtest guard fails.

## Code

| kind | its one builder | change |
|---|---|---|
| Inn row | `pkg/game/inn.go` hostInnProfiles, row type innProfile | `questBoard` flag became `board *innBoard` (awardCaption, awardColumns) |
| board page | `pkg/game/innquestpage.go` questPage, pageRoom, questListButton | read the row's board; two package literals removed |

Remaining as code, with why: the card layout, the card text and the quest actions (questAction, takeMarkedQuest) are
keyed to the quest kinds table of story 1929 and to the page art, not to the Inn row. Row captions of the other
panels already were row text keys. The six callers of questPage ask the row's one board.

## Proof

| test | rules |
|---|---|
| `TestInnRowAsDataBuildsTheBoardPage` (new): a row added in the test builds its page through the same path | 1, 2 |
| `TestCheckInnPageNamesEachPlantedShape`, new case "a board read at a call site" | 3 |
| existing Inn, tavern and town tests (unchanged) | 1, 2 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`, `TestReleaseSecondInnPatrons`,
`TestReleaseSecondInnHireSeatAbout`, `TestReleaseSecondTownInnHireSaveAndFire`,
`TestReleaseSecondCampaignActorInnIdentity`, `TestReleaseReniestaTavernJoinAndMapKeepBothCharacters`.

## Open debt

- The main text row numbers inside the board (351, 352, 356, 357) are still literals in the one row; they move to
  text keys with the mod window's text form.
