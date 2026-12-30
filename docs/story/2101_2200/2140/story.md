# Paid lessons and gifts in town

## Result

A town button can sell a lesson, heal a hero or give an item.
The player sees the new balance and the selected member's new values.
If a later command fails, earlier payments and changes stand.
The school in Plagat offers lessons by button or from a list.

## Authority

- Owner «What was done above it stays»
- Owner «Every command answers with the new value»
- HERO-SKILLUP-073 and R2-ENGINE-486 describe the skill ceiling on awards.
- HERO-ORDER-014 and R2-ENGINE-321 bound current health and mana by their maxima.

## Rules

1. A town press can change the selected member. Loading, drawing and mission pages cannot issue these commands.
2. Payment takes the whole sum and returns the purse. Gold changes stay between zero and 2147483647.
3. Skill and stat changes return the new value within the displayed bounds. A lesson sets the level's experience.
4. Health stays at least one and mana at least zero. Raising a maximum leaves the current value alone.
5. A gift adds one item through the shop's pack checks. Experience returns actual gains up to the cap.
6. Zero leaves values alone. The handler keeps its initial view and reads new values from command results.
7. A refusal stops at its line and shows a reason. Changes, messages and UI answers above it stand.
8. A script error, exhausted budget or 65th acting call does the same and closes the window with file and line.
9. Both games save completed changes after a refusal. Loading applies no command again.
10. The checker names commands reached from a fill and unknown literal skills, stats and items.

## Code

| kind | its one builder | change |
|---|---|---|
| press | `pkg/modrt/pages.go` bindPages | return earlier answers even with an error |
| command | `pkg/modrt/action.go` actCall | spend, change a value, give one item or stop |
| experience | `pkg/modrt/events.go` experienceMethod | use the town recipient and the same gain list |
| member | `pkg/game/modtown.go` townAct | resolve identity and use the school, potion and purse operations |
| pack | `pkg/game/shopgoods.go` dealGoods | admit the gift with the shop's holder and size checks |
| press result | `pkg/ui/modpages.go` pressView | apply answers before showing the error |
| drawing checks | `pkg/modrt/pagecheck.go` drawChecks | collect literal names and check items with the installed table |

## Proof

| test | rules |
|---|---|
| `TestTownCommandsStopAtTheFailingLine` | 1, 2, 3, 4, 5, 6, 7, 8 |
| `TestTownSaveKeepsCommandsBeforeRefusal` | 7, 9 |
| `TestTownRoomCalls` | 1, 6, 7, 8, 10 |
| `TestTownRoomFromSquareToExit` | 1, 7, 8 |
| `TestSchoolTrainingRoutesShareOneRule` | 3 |
| `TestTownAttributePotionLimitsAndRefusal` | 3 |
| `TestSecondShopPurchaseEntersTheBagAtItsInsertIndex` | 5 |
| `TestTablesEqualTheReplacedWords` | 7 |

Release tests at the release: none.

## Open debt

none
