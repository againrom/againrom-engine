# A mod's spell book of up to 28 positions widens the in-game book bar

## Result

A mod whose Spells page gives the book 25 to 28 positions now plays every position in the book bar of
both games. The bar keeps its two rows and grows to 13 or 14 columns, its panel art extended by
repeating one of its own column strips. Each position is drawn, shows its tip, arms its spell on a
press, binds to a quick key and keeps its spell through a save and load. The town shop's book shows
positions 25 to 28 on a second page, turned by a press on the book.

The game's own book of 24 positions draws exactly as before, in the bar and in town, and the map
editor's book pages and limit follow the new maximum.

## Authority

- Owner: «как это мы не умеем еще увеличивать саму книгу!»
- Owner, on the mockup: «делаем книгу A, все и так работают на широком экране».
- Variant A of the mockup (review `book-wider/RESULT.md`): two rows, more columns, the panel art repeated.
- Standing rulings: one builder per kind; SAV holds 28 book slots; above 28 the save is SAVX (story 1671, paused).

## Rules

1. A book of 25 to 28 positions draws two rows of half as many columns, centred, with the gold wings beside.
2. A book of 24 positions or fewer draws the installed 12 columns exactly as before, in both games.
3. A wider bar shows each installed cell at its own position and repeats the panel's third column strip.
4. A position past 24 shows its spell's installed or mod picture, or the unknown cover.
5. Every position of a wider bar takes hover with its tip, a press that arms its spell, and a quick key with its mark.
6. A spell at position 28 stands there after SAVE and LOAD, current, armed and bound as before, in both games.
7. The mod reader takes book_size and book_position 1 to 28, the SAV book's slots; 29 is refused with mod, file, line.
8. The bar never exceeds its band; the game frame is at least 1024 wide, where 22 columns fit, so 28 always fit.
9. The editor's book pages draw the game's columns for their cells; the + tip says at most 28 cells, as a save keeps.
10. The town book stays in its 480-pixel strip beside the hero figure, in pages of its installed 12 columns and 2 rows.
11. A town book of 25 to 28 positions shows 1 to 24 on page 1 and 25 to 28 on page 2, each with its picture and tip.
12. Opening a two-page town book and each press on it turn the page and name it on the shop's message line, EN and RU.
13. A town book of 24 positions has one page, says nothing and draws as before, in both games.

## Code

| kind | its one builder | change |
|---|---|---|
| book bar shape | `bookBarRect` with `bookColumnsOf` (`pkg/ui/hud.go`) | columns from the book's positions, at most the band's; rows and height stay 2 and 85 |
| book cell geometry | `bookCellRects` | centres an atlas of any column count; shared by paint, hit test, tip, press, quick keys |
| book panel art | `drawBookGround` | past 12 columns: installed head and tail, repeated third-column bay, each installed cell at its position |
| book bar painter | `composeOriginalSpellBar` | takes the bar's columns; the mission bar, the town book (12, a page) and the editor book call it |
| town book pages | `TownBookPages` (`bookColumnsOf` in pages of the strip's columns), `townBookFirst`, `turnTownBook` | the page's positions go to the one painter and `bookCellRects` hit test; message `town.book.page` |
| book positions | `Viewer.SetBookPositions`, fed by `pushSpellbook` | the map's book rows each frame, with or without a hero |
| mod book limit | `rules.SpellBookPositions` (`SpellBookMax`, the SAV `BookSlots`), `SpellGameProfile.Edited` | 28; the mod reader's ranges read it |
| editor book pages | `MapEditor.modBook`, `unitBookSpec`, tip `editor.spells.full` | width and columns from the book's cells |

Icons past 24 come through `SpellEntry.Icon` and `markMovedSpells`, unchanged. No second builder was added.

## Proof

| test | rules |
|---|---|
| `TestA28CellBookDrawsFourteenColumnsWithEachInstalledCellInItsPosition` | 1, 3, 4 |
| `TestOriginalBookRowsAndPointerIdentity`, `TestWidescreenBookKeepsClosingSeamAtOuterEdge` and the other bar tests, unchanged | 2 |
| `TestTheLastCellOfA28CellBookTakesTipPressAndQuickKey` | 5 |
| `TestAModBookOf28PositionsPlaysItsLastCellThroughSaveInTheFirstGame` | 1, 5, 6 |
| `TestAModBookOf28PositionsPlaysItsLastCellThroughSaveInTheSecondGame` | 1, 5, 6 |
| `TestParseSpellsTakesABookOfTheSavesPositions`, `TestSpellSwitchRefusalsNameTheLineAndTheLimit` | 7 |
| `TestEditedGrowsEachGamesBookToTheSavesPositions`, `TestEditedRefusesNameTheEditAndTheLimit` | 7 |
| `TestTheBookBarTakesHalfItsPositionsAsColumnsWithinItsBand` | 8 |
| `TestTheEditorBookOf28CellsIsTheGamesFourteenColumns`, `TestSpellsPageBookIsTheGamesBookPainter` | 9 |
| `TestTheTownBookOf28PositionsShowsPositions25To28OnItsSecondPage` | 10, 11 |
| `TestTheTownBookOf24PositionsIsUnchanged` | 13 |
| `TestTheFirstTownBookOfAModBookOf28PositionsTurnsToPositions25To28`, `TestTheSecondTownBookOfAModBookOf28PositionsTurnsToPositions25To28` | 11, 12, 13 |

Release tests at the release, on EN and RU: `TestReleaseAModBookOf28PositionsDrawsTheInstalledCellsInFourteenColumns`,
`TestReleaseDownWithOrcsSecondMageOpensHisBookAndCasts`, `TestReleaseModSpellEditsReachACastAndTheSave`.
Renders of both games at 1920x1080: review `story1861-book-wider/` (not committed).

## Open debt

- A book above 28 positions waits for SAVX (story 1671, paused).
