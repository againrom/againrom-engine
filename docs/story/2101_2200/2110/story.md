# A mod brings a spell of the other game

## Result

A modder of the first game presses one button on the Spells page and the mod has Ice Missile, Blizzard or Diamond Dust.
The spell stands in the book under its own name and picture, and a mage learns it from a shop's book.
Scrolls, staffs and creatures cast it, it flies with its own picture and sound, and a save keeps it.
Creatures of the second game bring these spells with them, so its druids shoot their ice again.
A mod of the second game takes Fire Sacrifice and Freezing Cloud; its shops do not sell them.

## Authority

- Owner: one spell catalog, one name per spell; the other game's spell is a table row and files of the mod.
- Owner: the creatures of the second game come with what they fight with.
- `DIV-7803`: the fixed numbers. `DIV-7804`: the book. `DIV-7805`: the cast. `DIV-7806`: the two spells left out.

## Rules

1. The first game lacks Ice Missile (5 in its own game), Blizzard (7), Diamond Dust (16) and Summon (25).
2. The second game lacks Fire Sacrifice (4 in its own game), Freezing Cloud (7) and Meteor Storm (21).
3. The name decides. A brought spell has one fixed number that no spell of the game holds, in every mod.
4. A row brings a spell by its table cells. Two mods with equal cells agree, two that differ are refused.
5. The button copies numbers, name, icon, cast and burst pictures and sounds, and marks the row as copied.
6. Without the other game's folder the button is shut and says why.
7. The page edits a brought spell like any other. It takes it out unless a creature of the mod casts it.
8. The book gives it the first free cell. The first game's shops sell its book and scroll; a mage learns and casts it.
9. It is aimed, flies, is drawn and hits as in its own game.
10. A creature taken from the second game brings the spells it casts. Summon is named as missing.
11. SAVE and a cold LOAD keep the spell, in a mission and in town, for a mage who knows no other spell too.
12. Without such a mod no number past the game's own names a spell, and saves and digests keep their bytes.
13. A SAVE made while a brought area spell stands loads, in both games.
14. A town SAVE loaded after the mods dropped a spell takes it from the mage with its books and scrolls, and lists it.
15. The script pages offer a brought spell, by its arm among the area spells too.
16. A character file of the second game keeps the brought spells while the mod is on.

## Code

| kind | its one builder | change |
|---|---|---|
| spell catalog | `rules.GameSpellOf`, `BroughtSpellNumber`, `PictureOrigin` | the brought spells and their numbers, as data |
| mod data kind | `mod.ParseSpells`, `mod.MergeSpells` | `table`, `effects`, `name`, `cast_sound`, `burst_sound`, `homing` |
| spell table | `mapload.SpellRules` over `BringSpells` | the mod's rows past the game's |
| cast arm | `sim.AssignBroughtArms` | a brought row takes its own game's arm, at the table and at LOAD |
| book | `sim.LearnBookSpell`, `sim.RefreshBook` | a brought spell past the record's 28 |
| flight, pictures, sounds | `buildFlightInputs`, `setModSpellPictures` | a brought picture's life row and sound slots |
| spell import | `importOtherGameSpell` over `otherSpellRow` | the whole spell; the creature import calls the same |

## Proof

| test | rules |
|---|---|
| `TestABroughtSpellHasANumberOfItsOwnAndTheSaveKeepsIt` | 3, 4, 11, 12, 14 |
| `TestReleaseASpellOfTheSecondGamePlaysInTheFirst` | 5, 7, 8, 9, 11, 13, 15 |
| `TestReleaseSecondGameKeepsTheBroughtSpellsOfTheFirst` | 13, 14, 16 |
| `TestSpellCatalogProfilesReproduceTheReplacedTables` | 1, 2 |
| `TestSpellsPageCopiesTheOtherGamesPicturesAndPublishWarns` | 6 |
| `TestReleaseTheCreatureSetOfTheSecondGamePlaysInTheFirst` | 10 |

Release tests at the release: `TestReleaseASpellOfTheSecondGamePlaysInTheFirst`,
`TestReleaseTheCreatureSetOfTheSecondGamePlaysInTheFirst`,
`TestReleaseSecondGameKeepsTheBroughtSpellsOfTheFirst` (second game).

## Open debt

- Summon and Meteor Storm wait for a wider known-spell mask; Summon also for the creatures it makes.
- No shop of the second game sells a book or a scroll of Fire Sacrifice or Freezing Cloud: its bag has no form for them.
- No test reads the area list of the script pages for Freezing Cloud.
