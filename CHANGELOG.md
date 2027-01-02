# Changelog

What changed in each release, in plain words for the people who use it. A
release lists every change since the previous release, including fixes that
reached `main` between releases. New entries go under Unreleased; a release
renames that heading to its version.

Each entry goes under one of three headings, in this order, and an empty
heading is left out: `### For players`, `### For map makers and modders`,
`### For developers`. An entry is one or two short sentences on one line: what
the reader now sees or can do, then, if it helps, what was wrong before. Use
the words a player sees in the game, not internal names: no routines, file
fields, record or row numbers, claim or divergence IDs. An entry starts with
the tag of what it changes: `[ROM1]` the first game, `[ROM2]` the second game,
`[BASE]` both games, `[Starter]` the starter. A change no player, map maker,
modder or developer can notice gets no entry.

The newest three releases stand here. Older ones are kept word for word in
[docs/archive/changelog](docs/archive/changelog).

## Unreleased

### For players

- [BASE] On a Mac the first press of the left mouse button on a mission map no longer freezes the game. Every version since 0.179.0 stood still there for good, and earlier ones at the first picture with "Keep the mouse in the game window" on. Mac builds come only with a release: a Mac player gets this now only by building the main branch himself, otherwise with the next release.
- [ROM1] With mods: after a won mission whose next mission has no place on the world map, the town shop now has new goods when the party comes home. In the game itself every next mission has its place on the map.
- [Starter] Mods are now taken from the `mods` folder beside what you start, on macOS beside `AgainROM.app`; the packages bring one example there, switched off. Before, macOS and AppImage players had to find a hidden folder.

### For map makers and modders

- [BASE] Moved quests and talks keep their words in the installed language. The Towns page shows where to write a missing translation.
- [BASE] The map editor keeps a title and a briefing typed for a mission whose map only carries the mission's number as its file name, and the payment of a tavern quest that leads to it. They were gone after Save. The mod gets a line for that mission, and Undo takes it away again.
- [ROM1] Changing one of the game's own tavern quests in the map editor leaves its talk in the other language as the game has it. The editor wrote "Hello, traveler." there.

## 0.185.0

### For players

- [BASE] The game saves in every state of a mission or a town, and such a save opens. A unit that had been on patrol and then got another order could stop every save of the mission.
- [ROM1] Towers and other buildings that cast spells go on casting after you load a saved game. They fell silent, as in the original.
- [ROM1] Selling a thing in the town shop no longer closes the game after a won mission whose next mission has no place on the world map, when that mission had been loaded from a save. One player also met a crash at a sale in Plagat after the escape from the monastery. We could not repeat his way there, so if it happens again, please send us the file from the `crashes` folder.
- [BASE] A network game needs this version on both sides: players of other builds cannot play together with this one.
- [BASE] If your game files differ from those of the other player, the connection window now lists the files to check before you play. Previously the game could break off during a mission.
- [BASE] In a network game, closing the window now says that your hero could not be saved, and waits. An order to a cell far off the map or a shop deal with an item no game makes, which only a spoiled message or a changed program can bring, no longer stops or spoils the game of the others.
- [BASE] With the spell book shut, pressing the key of a scroll and then the key of a spell now casts the spell and keeps the scroll. The click used to spend the scroll.
- [ROM2] Mods can now bring new towns to the second game. A save made in such a town does not open in an older version. Without the mod it opens in the nearest town of the game.
- [ROM2] A mod can now close a town of the second game. The party can always leave such a town, but cannot come back to it.
- [BASE] A thing of a mod stays one thing when the mod goes off and on during missions that guests play, and it follows the one who had it, whether he waits or plays. A hero could come home with two of it, lose it for good, or see it go to a guest.
- [ROM1] A thing made of a mod's own material gets that material back in whatever order the mods are turned on again, also when you put on one of a stack while the mod was off. It stayed plain for good.
- [BASE] A hire of a mod now belongs to his mod. With that mod off and another on whose hire has the same number, the men you hired became the other mod's, or his man went along unpaid. Now he waits for his own mod, and the other mod's hire is offered anew at his own price.
- [BASE] A map of a mod keeps its own creatures, buildings, objects and things when another mod changes the load order of the mods it requires. A pine on the map could stand as a rock.
- [ROM1] After a won mission the tavern never has more men of a squad than the full squad. A hired Catapult or Ballista adds nothing to the tavern's stock after a won mission, as in the original: the tavern gets it back after the next mission you win without it.
- [ROM2] A town saved while a mission of a mod is open on the map keeps everything also when the second copy of it inside the file is damaged. The file could name the wrong place of the party.
- [ROM1] The load window names the town your party stands in with readable letters after the mod of its own town is off. A Russian name came out unreadable.
- [ROM2] Play now plays after Stop once the music has faded out. The track stopped at once, and so did the music of every later screen.
- [BASE] A selection stays when you open the menu during a right-button drag.
- [Starter] After a press that starts the game, a mission or the editor, the start buttons turn grey for about five seconds, so fast clicks start one game. They come back at once when the start fails. Every click used to start another game.
- [Starter] With close on Play set, a wrong flag in the extra arguments now shows a message. The starter closed and the game ended without a word. A check with `-help` in the extra arguments no longer says that it passed.
- [Starter] A settings file written by hand is read right with a mod section in capital letters and with one mod listed twice.

### For map makers and modders

- [ROM2] A mod can now add a town to the second game: a `[[town]]` with a new `id` and `key` in `data/towns.toml`. After the win of the mission in `opens-after` it stands on the world map. It has a square, music, an inn for the rows of mods and a shop, and `stock` says which town of the game the goods follow. The example `lantern` is such a town.
- [ROM2] `closes-after` in a `[[town]]` row takes a town of the second game off the world map after the win of a mission, and `off = true` takes it off from the start. It works on Kaarg, the town of the druids and a town of a mod. If a main mission is given only in the closed town, the check refuses the mod and says which row to write. The example `kaarg-burnt` shows it.
- [ROM2] The Towns page of the editor adds a town to the second game, sets when a town opens and closes and whose goods its shop sells, and closes Kaarg or the druids' town. The mark of a mod's town is dragged on the World map page in both games. The assistant does the same.
- [BASE] A mod script can give a unit of a computer player an order with `order_unit`: move, attack, patrol, guard, defend, follow and the rest. The check names a wrong order or a target the order does not take.
- [BASE] A mod script can hurt a unit with `deal_damage`, and the unit can die of it. Loot, the count of kills and `on_kill` come as after any death, and `on_before_damage` is asked about it with the cause `"script"`. In the example `thorn-ring` a silver ring hurts the enemies beside its bearer.
- [BASE] A mod script can cast a spell with `cast_spell`, from a unit or from a cell, without mana and book. A save keeps the spell in flight, the fire it leaves and the poison. In the example `burster` a dying orc leaves a Fire Ball.
- [BASE] A mod script can take a unit off the map with `remove_unit`: no body, no loot, no experience. Heroes and the people a mission needs stay. In the example `familiar` a squirrel keeps the hero company for thirty seconds.
- [BASE] `on_item_used` tells a mod when a unit spends a potion, a scroll or a book, and how much health it gave. `on_gear_changed` tells when a hero changes what he wears, with the things he put on and the things he took off.
- [BASE] A mod can put its small button into each of the four corners of the statistics card below the portrait in a mission. It works like the one in the corner of the portrait.
- [BASE] A map added to a mod and opened in its tab now stays unsaved until it is written. Switching tabs or closing it dropped the map without a word, and Save mod then wrote a mission that named a missing file; such a save is now refused.
- [BASE] Redo of a town's name or of an added character brings its name back in both languages after you typed a text in another tab. A town lost its name without a word, and a character showed the other language's name or could not be redone.
- [BASE] A new title or briefing of a mission whose texts stand in page files now changes one language. The game in the other language showed the new text in place of its own page, and the editor showed one language's page under both.
- [BASE] Undo after saving a renumbered global gives back the maps that are not open and the town offers. An offer naming the global made Undo refuse.
- [BASE] The editor takes a new text of a town talk on the English second game; it refused every one. A line of a game text that a mod leaves as it was stays byte for byte.
- [BASE] In the map editor, units keep the colours of their player on sharper unit pictures.
- [BASE] The check of a mod names an item that is sold in shops and has no price, and says plainly when two mods bring a hire under one number. It no longer calls a right script broken over a count, a reach or a hire level held in a name; a wrong number written in the call itself is still named.
- [BASE] Two mods that set one town's name or brief, one as text and one by a key, are now refused without a load order, as the guide says. The same holds for `stages` and `from` of an inn row, and a later tavern or shop row of one chapter keeps an earlier mod's `from`.
- [BASE] The command-line check of a mission opens the map the game opens when a mod replaces it for one class or sex.
- [BASE] Known, to be cured later: when a mission has no row of its own, the editor puts the payment of its tavern quest back to 0. Write the `[[mission]]` row by hand.
- [BASE] Known, to be cured later: the editor saves a size or a join that does not fit without a word, and the mod then does not start. Undo and Save put it right.

## 0.184.0

### For players

- [BASE] Saves open when their mods were switched off, removed, changed or put in another order. The load window lists what is missing. The things of a mod that is off come back when you turn it on again, and in the same mission its creatures and buildings too.
- [BASE] The game no longer stops for a moment when it saves by itself or on F2 in a large mission. The file is written while you play on, and the word that the game is saved comes when the file is there.
- [BASE] A mage can cast several support spells by himself. Ctrl+right click in the book adds a support spell or takes it out, and he casts them in the order you added them, shown as A1, A2, A3. An attack spell still stands alone.
- [BASE] As in the originals, an attack spell armed with the Cast button, C or a hot key while the book is shut can be cast at your own and allied units and at the caster himself. A mage you order to attack your own or an allied unit uses his marked attack spell on it, but never picks your own units by himself.
- [BASE] With the spell book open, the Cast button and C do nothing, as in the originals. With the book shut, a spell you pick in the book they open is ready for that one cast. A scroll you took aim with stays aimed while you choose another spell.
- [BASE] Ctrl-click the ground in either game, or an enemy unit in the second game, to move and fight along the way. Press A first to attack one target. Holding Ctrl after choosing Move, Defend or Swarm keeps the pointer for that order.
- [BASE] As in the original games, clicking a building with the attack cursor sends your units to the clicked spot, and only spells can damage buildings. Shots at every building now show an arrow.
- [BASE] The two weapon sets stay with your hero or companion after a mission: in town, in town saves and in the next missions. With the example mod Two weapon sets, a weapon or shield you change yourself stays in hand until the fight ends. On a Russian install the captions of the sets show their words instead of question marks.
- [ROM1] After you hire men in the tavern, or load a city or restart a mission that brings them back, the school trains your hero at once. Before, Train did nothing and said nothing until you bought or sold something in the shop. If a fault keeps the school from training, it now says so.
- [BASE] In town, a potion of Body, Reaction, Mind or Spirit raises that attribute permanently, up to its limit. A regeneration potion drunk in town lasts its full time in the next mission, and a potion can fill the health or mana that a higher maximum left short.
- [BASE] After you load a game, the shop shows new goods on your next return to town and after your next rest. They used to repeat after every load of the same save.
- [ROM1] The shop's shelf of magic things holds more pieces, most of all in a rich shop. Using a scroll without a spell in the town shop consumes it and applies its effect.
- [ROM2] The town shop opens with its first shelf listed instead of six empty cells. Matching potions from different shelves share a space on the deal table, and Undo returns each potion to its shelf.
- [ROM2] A saved game opens in most cases even when a part of the file is damaged. If something is lost, the Load page says what.
- [ROM1] Old saves with a companion mage, or with a poisoned flying unit that had died, open again. You can save while a hero walks into range to cast two scrolls.
- [BASE] After you open a save of the original game, the dead of the map lie the way they fell. In the first game, if you then create a unit with the `#summon` command on your own unit, your next save opens again.
- [BASE] A flying enemy that disappears while a mage walks into spell range no longer keeps you from saving the mission. An arrow in flight at a building or a missing target no longer stops you from raising the dead after a load.
- [BASE] If another program writes to your saves meanwhile, its files stay as they are: a failed save says where your previous one is, Delete keeps the new file, and the list marks a save that is held open.
- [BASE] Body, reaction, mind and spirit a hero gains in a mission count once. When a companion joined, or after a load with one, they counted again.
- [BASE] A mage at full mana gets the extra mana when an item raises the maximum, and putting it on and taking it off no longer costs mana.
- [ROM1] A hero who fell while a spell's effect was on him and was still lying at the victory comes to town with the highest health and mana his experience has earned. He used to get them only at the next mission.
- [BASE] A companion placed by the map starts with its health and mana, even if you met him before or a mod changed him. The prisoner in mission 100 stays down until he is raised.
- [ROM1] A companion who first joins a guest party during a mission keeps the gear and skills earned there when you recruit him later. Drain Life no longer makes a neutral side your enemy.
- [ROM2] Wooden bridges two cells wide are drawn. In mission 53 and a few other maps the party walked across them over open water. Equal things on the ground join into one pile whoever dropped them, as in the original.
- [ROM2] The inn's enchanting of a worn weapon that casts a spell destroys the old weapon, which stayed in the pack, and the new one casts at its raised strength. In an inn talk a guest speaks with the face the inn shows for him.
- [ROM2] New Character of a campaign asks only the name, as the original does, and in multiplayer the Name and Clan lines stand inside the scroll. F2 explains why you cannot save during a conversation, behind a mission result, in a shop or inn, or on the world map.
- [ROM1] Game Options shows hints for its settings in the language of your installation. After a replay the film list returns on a black background, and the world map no longer shows other scrolls when the game sends your party straight to a mission.
- [BASE] Choosing a reply by number in a mission keeps your units selected, and clicking the same slot on two different heroes no longer uses an item or takes it off. In the Drop Gold window the first digit you type replaces the starting zero.
- [BASE] A key that changes the game speed or another setting, and a volume slider, no longer stop the game for a moment. A long stay on a large map no longer fills the memory with map pictures.
- [BASE] In single player a shop on the map no longer shows the enter pointer, and a click on it is a click on an ordinary building. Network games are unchanged.
- [BASE] A network game needs this version or newer on both sides: players of older builds cannot play together with this one.
- [BASE] When you rejoin a running network map, your hero keeps the gold, items and experience earned with another host, even after losing the connection. Joining fetches the updated map even if the host only moved a tree by one cell.
- [ROM1] In a network game, a spell you cast at a unit whose player leaves is cast at the spot where the unit stood. Your mage used to stop and drop the spell.
- [ROM2] When a player leaves a network game, the inn quests he took no longer stop others from getting the same targets. The host sees when the other player's character is too weak or too strong for the map. In Russian deathmatch and team games Bless uses the damage factor for the power of the spell.
- [BASE] Creatures, buildings and spells that a mod adds show the names the mod gives them. A mod's Russian words above a unit are drawn as letters, where they came out unreadable.
- [BASE] A save that holds a mod's creature of negative health opens again, and the game saves while a spell such as Fire Ball burns on the ground by a mod. After a mod update a treasure in your bag no longer turns into a different item in the second game.
- [Starter] The modules page shows eight rows at a time. Click a title to read the full description and any reason for refusal, or use the checkbox to turn the module on or off.
- [Starter] The mission list shows only the map that will start and hides missions switched off by a later module. On the demo of the first game, Start mission opens the chosen mission with the default party. The line "Load unmarked saves", which changed nothing, is gone.

### For map makers and modders

- [BASE] A mod can bring hires of its own to the tavern or the inn of either game: a person or a creature, with his gear, price, squad, rest and recovery. He can tell of himself when Talk is pressed and have a figure of his own at his seat.
- [BASE] A mod can change the game's own hires: the price of one man, the level, the town that offers them and whether they are offered at all. In the first game it also sets the size of a squad, up to 12 men. The Towns page of the map editor lists the hires and edits them.
- [BASE] A mod can put a button on a town square and open a room of its own with panels, a hero pane, a pack and a spell book. Its buttons can charge gold, teach, heal and give items or experience. The example school sells lessons in Plagat, forge is a smithy and enchant an enchanter.
- [BASE] Buttons of a mod's window on the map can do the same during a mission, alone and in a network game. They can also call a unit, change a relation and write above a unit, as an event does.
- [BASE] A script can change harm before it is dealt with `on_before_damage`, so a mod can add dodging, critical hits and shields. `on_damage` tells of every loss of health by a blow, a spell or poison, and `on_spell_hit` of every spell that reaches a unit. See the examples ward, vampire and mender.
- [BASE] A script can act when a mission starts, when it is won, once in each second of it with `on_second`, and between two missions with `on_between_missions`. In every event of a mission it can pay or charge gold, give an item or experience and change a unit's health, mana, stats and skills.
- [BASE] A script can put a creature or a person on the map, find the units near a unit or a cell, and read and change how the players of a map treat each other. In the example avenger another orc comes after the killer of one, and in truce a beaten side makes peace with you.
- [BASE] A script can act by chance with `chance(percent)`, take things out of a pack with `take_item` and ask with `has_room` whether a pack takes an item. The example bones changes five bones for a ring.
- [BASE] A mod can keep its own numbers for a mission, a campaign or a hero: they are saved and shown in its windows. A script also reads and changes the global variables of its own maps, on the map, in a town and between missions.
- [BASE] Scripts can read a unit's kind, place and effects, what a hero wears and carries, and any item by name with its price, weight, damage and who can wear it. The modding guide lists every field and shows which call runs where.
- [BASE] `give_item` takes an item by the word the mod files use for it, no longer by the name the game shows. One item name in a mod gives the same thing worn, in the bag and in the shop, and `-check` names a line that now gives another thing.
- [BASE] Several mods can have `on_cast`, `on_walk_cast`, `on_training`, `on_clear_path` or `on_weapon` at once. The mod later in the load order is asked first, and `None` passes the question to the one before.
- [BASE] A mod can let a walking mage stop, heal or strengthen his own and go on to the same place, and let a computer fighter finish a fallen unit that blocks his way. The examples are march and clearway.
- [BASE] A mod can draw a small button with the picture of an item or its own 32x32 picture, also in the top right corner of the character pane in a mission, with a shortcut. Any button of a mod can be switched off with a reason in its hint.
- [BASE] Buttons and lists can each name their own handler, a button can run several commands in one press, and functions can stand in any order in a script. Town and map entries no longer appear in the game menu: add `ui.entry("game", ...)` for a row there.
- [BASE] A mod can replace a picture of the game by a PNG of the same size at the same path, and a sprite sheet, a font or a palette by a file of the game's own form, also through the map editor's Files page. A sheet can be a folder of PNG frames too.
- [BASE] A mod can bring the ground, buildings, objects, creatures, people, sacks, shots and spells of the map at two or four times the size, which the game shows when you zoom in or play in a large window. The example is sharp-ground, and the map editor shows such pictures at the same zooms.
- [BASE] A mod can move any mission on the world map, the game's own ones too: drag it on the World map page, which now opens for the second game as well.
- [ROM2] A mod can rename, describe and move the towns on the world map and give a town its own flag picture, square, inn, shop, sounds and music. An added mission pays the promised gold on the first win.
- [ROM2] The jobs one character gives at an inn can come in turn and stay on the map for a set number of main missions, and an inn talk can play once. A mod can also bring Iglez or Dina by a talk of its own, with a reply that refuses them. See the examples kaarg and ask-iglez.
- [BASE] A mission's gifts, statistics and party may depend on the main hero's class and sex, and a map trigger can ask for the sex. Mission adjustments can grant skill experience and set a minimum such as `">=45"`, and `"+N"` respects the mod's own skill limit.
- [ROM1] A shop or school hand-out added by a mod loads on a real install, and its mission is given and reported. A tavern talk without a mission can ask the player before a companion joins.
- [BASE] A mod's document folder can have its own sheet, arrows, OK button and text colour, and can show the current pages of Valuable Documents. A text with line breaks and a PNG with a palette or transparency now show there.
- [BASE] The mod check names, with file and line, script calls with wrong arguments or in a place where they cannot work, misspelt names of kinds, items, spells, skills and settings, and event functions that never run. What a script prints is shown with its mod, file and line.
- [ROM2] `-check` warns of things the second game passes over in silence, such as a school window or a road into a mission, and of a job that appears only when the party cannot visit that inn. It says what to write instead.
- [BASE] Check Map warns when a reply names an action or condition the map lacks, and when a script names a register or entry the mod lacks. A map with more than 16 players is an error: it cannot be packaged or tried until the extra players are deleted.
- [BASE] A trigger can put an item on a unit, and Check warns if neither a fighter nor a mage can wear it.
- [BASE] The map editor shows a mod's own pictures, faces and icons as the game does, and names its creatures and buildings by the mod's words.
- [BASE] Save in the map editor always writes the open map. A version another program put in its place is kept beside it as a copy, and such copies no longer stop a mod from opening or starting.
- [BASE] Undo with several maps of a mod open says when another tab has changed the same thing, and keeps the step. After a crash the editor reopens the map you were editing. The editor of the second game keeps unsaved work every five minutes too.
- [BASE] With several maps of a mod open, undoing and redoing a mission's title after you wrote a text on another map brings the text back too. A save after that used to write a mod the game refused to load.
- [BASE] New, copied and pasted units, buildings, groups, messages and speakers no longer take a name or number that something else still uses. Units pasted into another map stay with the player of the same name; if there is none, the paste stops and names him.
- [BASE] Deleting a player, a trap, a speaker or an action leaves alone what the map or the mod still uses, and roads follow a changed mission number. The editor names the files it could not check.
- [BASE] Editing a dialogue or a tavern talk keeps your comments, a broken dialogue can be removed, and the editor shows which replies give document entries. If files change while you unpack a mod over an existing folder, it names the file and asks again.
- [BASE] An assistant can use the map editor's tools without the editor window.

### For developers

- [BASE] `againrom -help` lists the command-line flags. An unknown flag is named with the nearest known one, and from a console no window opens.
- [BASE] A headless `capture` prints the words of a mod's page: its texts, values, list rows and buttons. A headless run can choose a row of a mod's list by its text or number.

## 0.183.0

### For players

- [BASE] Fighters can keep two sets for their hands, such as a sword with a shield and a bow. With the example mod Two weapon sets you swap them by a button or the swap key, and a fighter shoots from afar and draws the sword when the enemy comes near. Your orders come first.
- [BASE] With the example mod Experience for kills, fighting gives experience only for kills, to the killer or shared by the party, and the gain shows over each hero.
- [BASE] Press P to send all selected heroes for sacks, each to a different one. They keep collecting until none are left, and a new order takes just that hero out of the search.
- [ROM1] Rood Glaen can be healed and saved, so his mission can end. Raising a ghost from a corpse no longer turns someone else hostile or blames your healer.
- [ROM2] The town menu, the film list, the gold buttons, the save and load pages and the question before deleting a save stand where the original puts them.
- [ROM2] The inn sounds as in the original when a hire is refused and when you talk to a mercenary. In Russian shops, Undo and Exit play just the button sound.
- [ROM2] More things look and behave as in the original: the light on hills, ruined buildings, water with Lighting off, item sparkles, armour piercing of bats and spiders, the order of diplomacy news and the message colours.
- [ROM2] Shift selects your buildings, C leaves an open spell book alone, and a hero can use a signpost with a spell picked. A spell short of mana gets two tries. Ctrl+U cycles auto support, and the separate healing setting is gone.
- [ROM2] The pack and the selected hero carry through town, fallen heroes regain full defence after victory, and each mission starts without the messages of the last one.
- [ROM2] A mission save from the original game goes on where the fight stood: a blow in progress still lands, health and mana recover on time, and hired soldiers stay in your party. Heroes can put on and take off items with a custom price.
- [ROM2] In saves from the original game a unit whose way is blocked keeps to its order, area spells find a large creature on the cells it holds, and a skill that a worn item lifts above 100 is kept.
- [ROM2] After loading a mission, a hero who was walking goes on as if the game had never been loaded. Saves keep Invisibility, Bless, Curse and the items your heroes carry, and a save made after a hired creature died loads again.
- [BASE] A saved mission in which bodies have already vanished goes on exactly as it would have without loading, and a mission saved at the very moment a unit is felled loads again.
- [BASE] A doll a trigger gave to a unit goes with it when it dies.
- [BASE] The character sheet in town shows the same skill, chance to hit and damage as a mission when a worn item lifts a skill above the training limit.
- [BASE] A network game with mods goes on after a guest leaves: he or another player can enter the running map again.
- [BASE] Multiplayer lets you choose when several new characters appear, and warns if the address could not be saved. Sending chat no longer hides a finished map download.
- [BASE] Open mod windows in town, shops, inns, schools and on the world map with Alt+M or the button beside the picture. What you set there carries into the next mission.
- [BASE] A mod window on the map comes back after a dialogue, keeps what you typed and shows the allowed range of a number. A mod button without room on the screen is listed under Mods in the game menu.
- [BASE] With a mod that adds places for clothing, enemies, placed persons and hired creatures wear it too. It protects them, shows on their portraits and falls with them.
- [BASE] Loot sacks and flat buildings dim under Darkness and brighten under Light or beside a fire at night.
- [ROM1] Click the briefing scroll itself to start the mission. The party shield appears only at the start of a road.
- [ROM1] A tavern no longer gives a quest or companion after an earlier reply closed the offer. In a mod's town a quest you have taken is not offered again, and a save in the tavern keeps the one you have just heard.
- [ROM2] Modded inns give the quest you select when one speaker offers several, and follow companion and quest conditions for the whole visit.
- [BASE] In town talks, repeating an answer can now unlock another reply on the same page.
- [BASE] Scrolling the save list while holding a double-click cancels the click, so you cannot overwrite or load the next save by mistake. A save another program holds open stays in the list, and Load says why it cannot be read. Save writes over no file of the other game and none that changed since you opened the list.
- [BASE] Game Options keep your choices when saving them fails and you try again, and the Hall of Fame names the file it cannot read or write.
- [BASE] Mod missions give the right changes to the main hero and waiting companions, once each. If a mod changes the skill limit, it also holds in town for heroes from original saves.
- [BASE] A saved game and a network game always tell a mod apart by the very files that ran.
- [Starter] One click on Editor opens the map editor, without a question about the game. The starter keeps every crash report until you close it.

### For map makers and modders

- [BASE] One map editor serves both games. It opens maps and mods of either game in one window and turns into the editor of that game. A new map or mod first asks its game, and Maps of the game lists the maps of both.
- [BASE] The editor opens empty, and File lists recent maps and mods. Click a unit to select it, double-click or right-click to edit it, and hold Ctrl while clicking to turn it or the selected units.
- [BASE] Mods can react to attacks and kills, decide who gets experience and how much, and show text over a unit. The example killxp gives experience only for kills.
- [BASE] A mod can give heroes two sets for their hands and choose one in a script by the target and its reach, such as a bow for a flyer you order him to attack. The example hands is the whole mod.
- [BASE] Edit and save mod scripts in the editor without a map, jump to an error and preview a window with a sample hero. Changes made outside the editor are protected.
- [BASE] Mod windows have text fields, numbers with typed digits, drop-down choices, radio buttons and hints. They can set controls side by side and show a hero's portrait, worn things, pack and spells. The example card does it in one short script.
- [BASE] A mod that chooses a mage's spell can read what each attack would do: the damage, your own side in the blast, a damaging area already there, an aim ahead of a walking enemy and the price of a heal. The example tutor trains the weaker school this way.
- [BASE] F5 plays a mod together with the mods it needs, with your own settings. It names a mod that is missing, off, broken or of another version and says why a game ended at its start.
- [BASE] A test play keeps its own saves and settings, so your campaign stays as it was. Each game keeps its own test party.
- [BASE] Copy a village from one mod into another: preview it, give its units to other players and undo it in one step. Copying a map brings along the speakers its texts name and asks before replacing a different portrait.
- [BASE] Ctrl+F finds and replaces text across both languages and closed maps, with a preview of the old and new texts and an undo for all of it.
- [BASE] Pull an edge or corner of the map to change its size: only the pulled side moves. If a pull inward would cut off objects, scenery or an inn with its offers, the editor names them and offers to cut them all the same. The view zooms out until there is room around the largest map.
- [BASE] The mod check follows each starting hero through wins and town gates and explains broken links, missing roads and missions nobody can reach. The World map page shows the route of the hero you choose. The check also knows the outlines, colour tables and sounds of creatures.
- [BASE] Move old paths and Publish take the outlines, colour tables and sounds of creatures along. Moving files keeps what another part of the mod still uses and writes over no file another program changed.
- [ROM1] The mod check warns when a tavern, shop or school gives a mission only under a condition and names it. The campaign graph draws only the roads the game follows, through the town when it is open.
- [BASE] When a mod replaces a mission map for only some heroes, the campaign graph opens both maps and shows who plays each. One call of an assistant makes a draft map a mission for a class or sex.
- [BASE] Check Map reports broken scripts, triggers with a missing part, repeated script numbers, dialogues without a file, missing wins and starts blocked by buildings. It no longer flags correct player references.
- [BASE] The editor keeps your comments in a mod's files where you wrote them, and keeps the mod's API version. If another program changed the texts of a map meanwhile, its version stays or lies beside yours as a copy. If mod.toml is gone or cannot be read, the editor names the file and keeps your unsaved work.
- [BASE] Undo after switching tabs restores the mission you edited, maps with scenery can shrink, an unreadable file no longer stops the recovery copy, and closing the editor waits until that copy is written.
- [ROM2] Buildings you add stand whole in play, and ruins from the Structures palette can be placed. With a map open you can make a new mod by typing its folder, also from a map without a mission number.
- [BASE] Buildings with numbers above 32767 keep their script links and work as victory targets. Changing a building's number keeps its spells.
- [BASE] A person's card offers the places for clothing a mod adds, and a unit template can put such a thing on.
- [BASE] A weapon a mod adds can be held to chosen tiers and materials, so a named sword no longer turns up in shops and sacks as many swords.
- [BASE] A published or packed mod no longer carries the path to the other game's folder on your computer. A mission save made before does not load with a copy packed anew; your own folder or the earlier file still loads it.
- [BASE] Assistants work through 19 general commands on addresses, are told where an address can start and can save while the cursor stands in an unchanged field. The old command names are gone, so refresh the tool list.

### For developers

- [BASE] A mission can be run with mods without a window, so a mod can be checked from a scenario file. Shop scenarios pick the visible copy of an item after scrolling.
- [BASE] `savtool set` writes only to a new file and refuses numbers that do not fit.
