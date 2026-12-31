# A mod sets the price of a hire in the second game

## Result

A map maker can now give the hired people of the second game a price in gold, and another one from a later stage on.
The price stands on the person's seat in the inn, and Hire takes it from the purse of the party.
Whoever is dismissed before the march gives back what was paid for him, even if the price has changed or the mod is off.
With too little gold nobody comes and the refusal plays.
Without such a mod the inn, the campaign and the saves are as before.

## Authority

- Owner: hires with a price of a mod, and their dismissal.
- Owner: hired people follow the original in everything, so without a mod nothing changes.
- DIV-8047: the price, the short purse and the refund. DIV-8048: the paid sum in the save.
- DIV-4649: a hire the purse cannot pay has his button off, and a double click plays the refusal.
- DIV-4645: a hire who fell is lost when the result is stored.
- R2-ENGINE-380 (Medium): who offers hires 1 to 7, where and when.

## Rules

1. A `[[hire]]` table of `data/towns.toml` holds `hire`, `price` and, if wanted, `from`; `off = true` stands alone.
2. The row with the highest `from` not above the stage gives the price; 0 is a hire without a price.
3. Two mods that set one price need an order, and the check lists the override.
4. A hire the game has not, a price outside 0 to 999999 and a stage no inn is visited at are refused at their line.
5. A hire the campaign never offers and a price no stage can show are warned of.
6. The first game refuses the table with one message.
7. The seat of a priced hire shows the price at the lower left; no other seat of the campaign's inn changes.
8. Hire takes the price once and then plays the accept text.
9. A purse too short turns Hire off; a double click plays the refusal and changes no gold and no bank word.
10. Fire gives back the sum paid, not the price of now, and nothing when nothing was paid.
11. A won mission spends the sum; a restarted or left one keeps hire and sum; a lost hire takes his sum with him.
12. The paid sums go through SAVE and LOAD with the mod on, off and on again.
13. A sum of a hire who is not selected is dropped at LOAD, and a broken list is refused.
14. A save without mods and without a paid sum has no mod mark.
15. A writer of the towns file keeps the `[[hire]]` tables it does not change, with their comments.

## Code

| kind | its one builder | change |
|---|---|---|
| hire and dismissal | `pkg/game/hire.go` hireDeal.run | A deal may move gold and the bank word |
| hire offers | `pkg/game/hire.go` hireOffers | Price and purse for a priced hire of either game |
| data of a game's hires | `pkg/game/hire.go` hireProfile | Says whether mods price it and where each hire is offered |
| prices of the mods | `pkg/game/modhires.go` layerHires | New pass over the towns file |
| reader and writer of the towns file | `pkg/mod/towns.go` offerTables | One more table |
| room seats | `pkg/game/roompageview.go` buildRoomPage | The price caption of a priced seat |
| what a save carries | `pkg/game/worldcarriers.go` worldCarrierSet | One more row for the sums |
| mod mark | `pkg/game/modmark.go` modMark | The sums beside the reports |

## Proof

| test | rules |
|---|---|
| `TestAPricedHireIsPaidOnceAndGivesBackWhatWasPaid` | 2, 7, 8, 9, 10 |
| `TestPaidHireSumsSurviveSaveAndLoad` | 10, 11, 12, 13, 14 |
| `TestSecondGameModEditsAnInnTalk` | 1, 2, 3, 4, 5, 6 |
| `TestOfferTableRefusalsOfTheNewKeys` | 1, 4 |
| `TestTownsWriterRoundTripsATownATavernRowAndAnInnRow` | 15 |

Release tests at the release: none.

## Open debt

- The editor has no page for `[[hire]]`; it keeps the tables.
- Hires 8 to 20: whether anything offers them is unknown.
- A restarted mission and a fallen hire with a paid sum have no test of their own.
