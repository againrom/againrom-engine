# The starter opens on the menu page of the game

## Result

The starter opens on a page like the disc screen of the first game: a gold frame with rays behind it.
The logos of both games stand in it, cut from the player's own files, and a click on one starts that game.
Under them stand Modules, Missions, Editor, Settings and Exit.
The page looks alike in every state: a game with no folder is a grey name, and a first start has two.
RU and EN in the corner change the words of the starter, nothing of the games. This starter is version 1.0.

## Authority

- Owner: take the assets of the game as they are; the glow in an ordinary window is the base of the starter.
- Owner: how is the editor started for a certain game.
- Owner: the starter looks as alike as possible in every state, its letters do not depend on the install, and there
  is a fallback for every state, also when a file is not found. No frame where the game's cannot be drawn.
- Owner: the starter needs a RU/EN switch for its own texts, not for the logos; the first start has it too.
- `DIV-7793` to `DIV-7796` state the differences.

## Rules

1. A logo starts its game as Play does. Of several folders of one game the one used last starts.
2. The editor asks for the game when both have a folder and opens at once when one has.
3. A game with no folder is grey. A click takes its install the starter found, else asks for the folder, saved at once.
4. A folder of the other game is taken as such, and a line says so. With no game, a choice that needs one is grey.
5. The starter's words, a name without a logo among them, follow the player's choice, the base, then the computer.
6. Escape leaves a question, message or page. Tab, the arrows and Enter reach all; Enter puts a message away.
7. A refusal, a folder that is no game or a crash stands over the logos in full, in one language, with what to do.
8. Pictures are read from the archives at run time. The title is the first picture of its list an install holds.
9. A name in letters stands for a logo that cannot be read. Without the first game's frame there is none.
10. A choice of RU or EN keeps every folder, mod and option of a settings file the start could not read.
11. No mod is on after a fresh install. The line under a logo tells when a mod will not let the game start.
12. The page is laid out for 640x480 and drawn at the pixels of the window, which opens at 960x720 where it fits.
13. Pages behind the front page keep their layout and controls; `-screenshot-page` names the page to draw.
14. The rays take the colour of the game under the pointer, else turquoise with the second game alone, else violet.

## Code

| kind | its one builder | change |
|---|---|---|
| starter page | `app.layout`, `item`, `app.click`, `app.render` | `viewFront` is one more view; items gain a picture and letters |
| letters of the starter | `starterart.Word`, table `glyphs` | new; strokes of its own, no font file |
| starter caption | `captionRows` | the page's captions, the language row |
| starter settings file | `settings.store`, `app.writeSettings` | the language and each game's last base |
| picture cut | `starterart.ReadLogo`, `ReadFrame`, `DrawGlow` | new |
| search for an install | `launch.ProcessDirs`, moved out of the game | the first page asks it too |
| language of the computer | `systemlang.Code` | new |

## Proof

| test | rules |
|---|---|
| `TestFrontPageStates` | 3, 4, 5, 9, 12, 14 |
| `TestFrontPageChoices` | 1, 2, 3, 5, 6, 7, 11 |
| `TestSavingKeepsWhatThisWindowDidNotChange` | 10 |
| `TestReadLogoCutsTheTitle` | 8, 9 |
| `TestScreenshotWritesAPNGWithoutAWindow` | 12, 13 |
| `TestStarterWindowLaysOutInDevicePixels`, `TestStarterWindowRowHoldsItsForm` | 12 |
| `TestStarterFramesKeepTheirPixels`, `TestWindowShowsEveryCaptionInBothLanguages` | 13 |
| pictures of a refused start and a long message | 7 |

Release tests at the release: none.

## Open debt

- The pages behind Modules, Missions and Settings still have the old look.
