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

- [BASE] When a mod comes back during a mission that guests play, a thing of it that belongs to your waiting hero now waits for him. It went to the guest and could leave with her.
- [BASE] When a mod goes off during a chain of guest missions, a companion who waited and plays the next one no longer carries plain things in place of the mod's.
- [BASE] With the spell book shut, pressing the key of a scroll and then the key of a spell now casts the spell and keeps the scroll. The click used to spend the scroll.
- [ROM2] A town saved while a mission of a mod is open on the map now keeps everything also when the second copy of it inside the file is damaged. The file could name the wrong place of the party.
- [ROM2] Mods can now bring new towns to the second game. A save made in such a town does not open in an older 1.x build. Without the mod it opens in the nearest town of the game.
- [BASE] If your game files differ, the connection window now lists the files to check before you play. Previously the game could break off during a mission.
- [ROM1] A thing of a mod stays one thing when the mod goes off and on during missions that guests play, and it follows the one who had it, whether he waits or plays. A hero could come home with two of it, lose it for good, or see it go to another.
- [ROM2] A mod can now close a town of the second game. The party can always leave such a town, but cannot come back to it.
- [ROM1] The LOAD window now names the town your party stands in after the mod of its own town is off with readable letters and one full stop. A Russian name came out unreadable.
- [Starter] With close on Play set, a wrong flag in the extra arguments now shows a message. The starter closed and the game ended without a word.
- [Starter] A settings file written by hand is read right with a mod section in capital letters and with one mod listed twice. A check with -help in the extra arguments no longer says that it passed.
- [BASE] Closing the window in a network game now says that your hero could not be saved and waits. A selection also stays after the menu is opened during a right-button drag.
- [ROM2] Play now plays after Stop once the music has faded out. The track stopped at once, and so did the music of every later screen.
- [BASE] In a network game, an order to a cell far off the map, which only a spoiled message can bring, no longer stops every game of the session.
- [BASE] A hire of a mod now belongs to his mod. With that mod off and another on whose hire has the same number, the men you hired became the other mod's, or his man went along unpaid. Now he waits for his own mod, and the other mod's hire is offered anew at his own price.
- [ROM1] A hired Catapult or Ballista adds nothing to the tavern's stock after a won mission, as in the original. The tavern gets it back after the next mission you win without it.
- [ROM1] After a won mission the tavern never has more men of a squad than the full squad. A save that the original wrote over an older one could hold a squad twice, and both came back.
- [BASE] A map of a mod keeps its own creatures, buildings, objects and things when another mod changes the load order of the mods it requires. A pine on the map could stand as a rock.
- [ROM1] A thing made of a mod's own material now gets that material back also when the mod of the thing is on again before the mod of the material, or when you put on one of a stack while the mod was off. It stayed plain for good.
- [BASE] The game saves in every state of a mission or a town, and such a save opens. A unit that had been on patrol and then got another order could stop every save of the mission.
- [BASE] In a network game, a Shop deal of a changed program that brings an item no game makes is now refused. Such a deal left a game that could be saved and not loaded, and that nobody could join.
- [ROM1] Towers and other buildings that cast spells go on casting after you load a saved game. They fell silent, as in the original.
- [Starter] After a press that starts the game, a mission or the editor, the start buttons turn grey for about five seconds, so fast clicks start one game. They come back at once when the start fails. Every click used to start another game.
- [ROM1] The town shop buys and sells again after a won mission whose next mission has no place on the world map. Selling a thing there could close the game.

### For map makers and modders

- [BASE] Redo of a town's name or of an added character now brings its name back in both languages after you typed a text in another tab. A town lost its name without a word, and a character showed the other language's name or could not be redone.
- [BASE] A new title or briefing of a mission whose texts stand in page files now changes one language. The game in the other language showed the new text in place of its own page, and the editor showed one language's page under both.
- [BASE] The check of a mod now names an item that is sold in shops and has no price. It stood on the shelf and could not be bought.
- [BASE] Two mods that set one town's name or brief, one as text and one by a key, are now refused without a load order, as the guide says. The same holds for `stages` and `from` of an inn row, and a later tavern or shop row of one chapter keeps an earlier mod's `from`.
- [Starter] A double click on the map editor button now opens one editor. It used to open two.
- [BASE] The check of a mod no longer calls a right script broken over a count, a reach or a hire level held in a name, such as a count of 0 behind an `if` or one that grows in a loop. A wrong number written in the call itself is still named.
- [BASE] A mod script can take a unit off the map with `remove_unit`: no body, no loot, no experience. Heroes and the people a mission needs stay. In the example `familiar` a squirrel keeps the hero company for thirty seconds.
- [ROM2] A mod can now add a town to the second game: a `[[town]]` with a new `id` and `key` in `data/towns.toml`. After the win of the mission in `opens-after` it stands on the world map. It has a square, music, an inn for the rows of mods and a shop, and `stock` says which town of the game the goods follow. The example `lantern` is such a town.
- [ROM2] `closes-after` in a `[[town]]` row takes a town of the second game off the world map after the win of a mission, and `off = true` takes it off from the start. It works on Kaarg, the town of the druids and a town of a mod. If a main mission is given only in the closed town, the check refuses the mod and says which row to write. The example `kaarg-burnt` shows it.
- [BASE] A mod script can hurt a unit with `deal_damage`, and the unit can die of it. Loot, the count of kills and `on_kill` come as after any death. In the example `thorn-ring` a silver ring hurts the enemies beside its bearer.
- [BASE] `on_before_damage` is also asked about the harm of a script, with the cause `"script"`.
- [BASE] A mod script can cast a spell with `cast_spell`, from a unit or from a cell, without mana and book. A save keeps the spell in flight, the fire it leaves and the poison. In the example `burster` a dying orc leaves a Fire Ball.
- [ROM2] The Towns page of the editor now adds a town to the second game, sets when a town opens and closes and whose goods its shop sells, and closes Kaarg or the druids' town. The mark of a mod's town is dragged on the World map page in both games. The assistant does the same.
- [BASE] A mod can now put its small button into each of the four corners of the statistics card below the portrait in a mission. It works like the one in the corner of the portrait.
- [BASE] In the map editor, Undo after saving a renumbered global now gives back the maps that are not open and the town offers. An offer naming the global made Undo refuse.
- [BASE] The command-line check of a mission now opens the map the game opens when a mod replaces it for one class or sex. The guide no longer says in one place that such a row is refused.
- [BASE] In the map editor, units keep the colours of their player on sharper unit pictures.
- [BASE] The check of a mod now says plainly when two mods bring a hire under one number. The two examples of the guide no longer share a number.
- [BASE] A mod script can give a unit of a computer player an order with `order_unit`: move, attack, patrol, guard, defend, follow and the rest. The check names a wrong order or a target the order does not take.
- [BASE] `on_item_used` tells a mod when a unit spends a potion, a scroll or a book, and how much health it gave.
- [BASE] `on_gear_changed` tells a mod when a hero changes what he wears, with the things he put on and the things he took off.
- [BASE] The editor now takes a new text of a town talk on the English second game; it refused every one. A line of a game text that a mod leaves as it was stays byte for byte.
- [BASE] A map added to a mod and opened in its tab now stays unsaved until it is written. Switching tabs or closing it dropped the map without a word, and Save mod then wrote a mission that named a missing file; such a save is now refused.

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

## 0.182.0

### For players

- [ROM2] Saved games now keep your hero's class and face and the true kill count. Item classes and finished bodies are recorded correctly too, and older saves are corrected when loaded.
- [BASE] You can save and reload large missions with more than 65,535 saved records, including maps with thousands of separate loot items.
- [BASE] You can save immediately after a blast destroys a building queued for attack.
- [ROM2] A wall of earth can share a cell with saved darkness without blocking a save.
- [BASE] If saving a character fails between network maps, you can retry before leaving the map.
- [BASE] If an automatic save fails as you quit, the game stays open and shows the error. You can save again or quit.
- [BASE] Failed quick saves and automatic saves no longer leave an extra numbered copy on each retry.
- [BASE] You can delete a single save even when the disk has no room for another copy. A failed deletion closes the question.
- [BASE] F3 loads the latest quick save even if an older file was temporarily unreadable when you pressed F2.
- [ROM2] Typing a title on Empty Slot keeps older saves whose file names only look the same. A save that appears while the game is writing is kept too, under its own name.
- [BASE] Save and Load wait for automatic saves to finish before listing files.
- [BASE] The Load list refreshes a replaced save in the game folder even if its size and time stayed the same. Files too large to be saves are skipped.
- [BASE] On Linux, an installed save named like one in your own list opens its own file and stays read-only.
- [ROM2] The first automatic save counts time from arrival in town, so creating a hero takes none of the interval.
- [BASE] Leaving a multiplayer map keeps a character that a second copy of the game saved under the same file name.
- [BASE] Loading a damaged mission save with the wrong kind of item data now reports an error instead of crashing.
- [BASE] Loading a damaged save now reports an error if a weapon points to the wrong data for its spell.
- [ROM1] Loading a damaged save with a missing or invalid step before an attack now reports the error before play resumes.
- [BASE] A loaded original save now says when some hero roles of the mission were not restored.
- [BASE] Optimised pathfinding no longer hangs when neighbouring cells cost nothing to cross.
- [BASE] Loading during a spell keeps its pending impact sound without repeating the cast. It plays once when due.
- [BASE] Loading on pause shows active spell effects, including Shield rings, before time starts again.
- [BASE] A shot still in flight stays the same shot when you load a game and save it again.
- [BASE] Loading a save made while reading two scrolls now keeps the first spell separate from the scroll in hand when both spells can be identified.
- [BASE] A scroll deep in a large pack can target a fallen unit after loading a save.
- [ROM2] A spell shortcut now reads scrolls from the heroes carrying them.
- [ROM2] Adding a hero to the selection while aiming a book scroll includes that hero in the cast.
- [BASE] A staff can still fire a charged shot or cast an area spell where its target died.
- [BASE] Fighters keep attacking while their target falls. Once it dies, they finish any swing under way and look for another enemy on their next group turn.
- [BASE] A mage who gets back on his feet through an item while still in the first stage of dying now grunts when he drains life.
- [BASE] Fighters gain the accuracy and damage of a higher weapon skill as soon as it rises.
- [BASE] A mod can let fighters learn from misses and from wounds they survive. Choose the two shares in the starter.
- [BASE] A mod can help a party mage practise a weaker school or keep mana for healing.
- [BASE] When you select a group, the first unit in the order now determines which commands are available. The same order is used when picking a voice for the group.
- [BASE] A companion who changes sides no longer carries out a group order still waiting from the previous player.
- [BASE] In network games, pressing the pickup key during a swing now collects the sack after the blow.
- [ROM1] After loading a save made while a unit was turning, an attack order now lets the turn and the step it began finish first. Before, the unit turned to the target at once.
- [BASE] After loading a game saved mid-turn, a unit keeps facing the same way on screen until it starts walking or gets a new order.
- [BASE] After loading, a fighter who fell mid-step finishes sliding into place.
- [ROM2] Loading an idle unit no longer gives it an extra order, and a mission save now records a unit's speed on its current cell.
- [ROM2] A hero sent far away whose path is closed on the way now keeps the order and no longer starts attacking the units around him.
- [ROM2] After a failed escape, a computer mage can walk into Teleport range of the original target.
- [ROM2] After loading a save, a computer fighter who reached the end of his route can still attack nearby enemies, even when the occupied goal is several cells away.
- [ROM2] Abandoning or restarting a mission restores the shortcuts you had on entry, even after saving and loading in town.
- [BASE] A finished quest that later fails now gives a failure notice.
- [BASE] Scripts that return or swap units on the map now leave visitors inside shops and inns until they leave.
- [BASE] Network inns confirm a quest or reward only after the choice succeeds.
- [BASE] Inn rewards show the correct item count and label allies separately.
- [BASE] The quest panel keeps the target name shown at the inn.
- [BASE] A dialogue reply whose condition has ended no longer pays its reward. The page is shown again with the replies you can still take.
- [BASE] A shop now applies an attribute potion or leaves it where it was. Before, a failed drink could cost you the potion.
- [BASE] A potion drunk in a shop on a mission map now takes effect. Before, the whole visit's deal could be dropped without a word.
- [BASE] Returning a dragged item in a shop, or scrolling a shelf with the mouse button held, no longer uses that item or puts its replacement on the counter.
- [ROM2] If another customer buys the last item you are dragging in a map shop, the drag ends. Identical goods from separate shelf places stay separate on the counter.
- [ROM2] A shop returns the exact item you put on the table even when the game has no description of it.
- [ROM2] Drag one gold coin in the shop or hold Shift to lift the whole purse. Returning the coins temporarily raises the shown balance without changing what you can spend.
- [ROM1] After loading a town save with identical potions in separate stacks, you can sell the stack you choose.
- [ROM1] When a map shop has two equal stacks, returned goods once again join the first matching stack.
- [ROM2] Shop labels show the names that mods give to individual items.
- [ROM2] In town a hero or companion who carries more than he can bear now shows and saves his lower speed, as in a mission. Before, the town showed his full speed.
- [BASE] Mod clothing can have wear places of its own. It leaves the pack when worn, counts its protection, weight and magic, and shows in E, the shop and the inn.
- [BASE] A save in which extra clothing from a mod is worn is written as .savx.
- [BASE] Fighters and mages keep the same twelve equipment places and the same order of items in saves and loot.
- [BASE] The description of a spare weapon shows only its own spells.
- [BASE] Changing gear with a shortcut during a drag no longer lets you drop the replacement by mistake.
- [ROM1] An item dragged from the pack or the figure and let go over a hired man now falls at the feet of the one who held it. Before, it could fall on a cell next to him.
- [BASE] On a map without placed units, clearing a selection without a pack brings back the first hero's pack.
- [BASE] A mod can add buttons and windows, opened from a button or a shortcut set in Keys; a shared button offers a list. Up to three mod readouts can show on the map, hidden together or separately in Game Options.
- [BASE] Mod settings can change during a mission: shared ones under Mods in the game options, a hero's from the button beside his card. They stay after a save and go on to the next mission; in a network game the host changes the shared ones.
- [BASE] Mod pages use the settings window and show which mod they belong to. Long menus open a scrolling Mods list, and mods can add more pages to the main and game menus.
- [BASE] Ctrl+Shift+F9 in a mission, or when trying a map, shows the debug mode: every creature's orders, way and goal, even for creatures you cannot see. It outlines the areas the map's triggers watch and tells whether they have fired and their conditions hold.
- [BASE] After the `#show map` cheat the cards of enemy people stay open in later missions and after a load, until `#hide map`, as in the original. Before, you had to give the command again.
- [BASE] A speed, retreat or tips choice made by a key now says when it cannot be saved.
- [BASE] Pressing a volume shortcut at 100% no longer reports a save error on a read-only profile.
- [BASE] Turning on Animation and Lighting together now keeps both on after you press OK and after a restart.
- [BASE] Dragging from the minimap across the command bar no longer activates a command or swallows the next map click.
- [BASE] On custom maps, creatures and buildings of unknown types no longer appear on the minimap or respond to clicks.
- [BASE] Some custom buildings that look like shops no longer sell goods.
- [ROM1] A save marked as being in town now opens in town even if it also names a mission.
- [ROM2] Loading a victory when the campaign has already reached its final stage now starts the ending without another click.
- [BASE] Loading a victory that goes straight to the ending now skips the victory sound, the victory panel and the map music.
- [BASE] The credits music starts once, after the final movie.
- [BASE] After the computer has run long enough for its clock to wrap, a unit that has yet to speak waits two seconds to answer a selection and three to answer an order.
- [BASE] In network games the automatic spell mark stays visible while the order travels, so a second press switches it off.
- [ROM2] After joining a network game, press Ctrl+T to show or hide your current, average and peak incoming data rates.
- [BASE] In network games the debug mode of the map is off unless the host allows it in his starter. Each player then sees only his own creatures.
- [BASE] While the multiplayer map list refreshes, the host keeps the chosen map, and OK or Enter no longer starts the first map instead. Guests no longer see a brief switch to the first map.
- [ROM2] Replacing a multiplayer map under the same name now changes which characters can enter it as soon as you reopen the list.
- [BASE] The host sees the name of the map sent to the other players, even after replacing the file.
- [BASE] If a character file changes in the lobby, choose the character again before starting the map.
- [BASE] A host whose character has the exact name of a computer player must choose another map or rename the character.
- [BASE] Highlighting a grey map keeps the last playable map selected for the guest.
- [BASE] Create waits for a connecting player to send their character and receive the map.
- [ROM2] Joining while the host chooses a new map opens the same map list and chat for both players.
- [BASE] The waiting room shows Cyrillic map file names in the Russian menu font.
- [BASE] If hosting fails, a message on the map explains why you are playing alone.
- [BASE] Messages from a map stay out of the chat while choosing the next map.
- [BASE] When another player asks for more information in a conversation, you can read the next page too.
- [BASE] A repeating question in a network game now waits its turn behind other conversations.
- [BASE] A guest who starts a conversation sees the words and choices for their own hero. The host reads the same words.
- [BASE] A player whose unit triggered a question keeps the answer even if another trigger immediately gives the unit away.
- [ROM2] When a player leaves a team match, a rune still carried returns home as that player is removed. A rune dropped before then stays on the ground.
- [Starter] The starter's buttons now go down when pressed, light up under the pointer, act when the button is released and click with your game's own sound.
- [Starter] A missing game folder stays in Settings. Play and Editor use a working copy when one is available.
- [Starter] If the starter cannot save your settings when you switch games and play, it shows the first warning in full. The game still starts.
- [Starter] When the starter reads an old settings file, it keeps modules meant only for the other game off each game's list, even if you close it straight away.
- [Starter] The editor follows the modules of the selected game even when two starter windows save changes in turn.
- [Starter] If a module changes while you type a number, the starter keeps the edit with the same setting and drops it if that setting is gone.
- [Starter] The plus and minus buttons stop at the largest and smallest allowed numbers, even for the widest number ranges a module can use.
- [BASE] The starter now says when the game data passed its check. Starting the game can still require other settings.
- [BASE] The starter keeps the latest check result even when an earlier check finishes last.
- [BASE] The starter keeps quotes around names with spaces when you paste extra arguments.

### For map makers and modders

- [BASE] Saving one map keeps a copy of outside changes when you later save another open map over them.
- [BASE] Save As leaves another open map alone even if its file has moved.
- [BASE] Saving one map starts a recovery copy for unsaved work in the other tabs, even before the first timed copy.
- [ROM1] Saving a map leaves untouched dialogues alone and keeps a copy if you and someone else edited the same dialogue.
- [ROM1] Saving map texts leaves existing backup folders and nested translation folders alone.
- [ROM1] If replacing the text folder fails, the editor restores the previous map or keeps its backup.
- [BASE] If the editor cannot keep the current map and its texts in the mod draft, it explains why and keeps the mission open when you switch or remove it.
- [BASE] Closing the last map keeps unsaved changes to the mod in the mod window.
- [BASE] Undoing a mission removal after switching tabs no longer brings back discarded drafts from another open map.
- [BASE] Undo and Redo work on the mod title after switching maps and keep changes to other fields.
- [ROM1] Undoing a saved text change in a mod marks the map as changed and asks you to save before closing.
- [ROM1] Undoing a new event page and saving removes the page from the map folder.
- [ROM1] Publishing saves changes in all open maps before building the mod archive.
- [ROM1] Publishing a mod with dependencies checks new mission reports against the dialogues you just saved.
- [BASE] Publishing warns about pictures copied into this mod, including those in disabled entries. Pictures from required mods are no longer listed.
- [BASE] New packages and test play report mission file errors. Recovery keeps unfinished missions beside the map.
- [BASE] New mission packages keep character adjustments and the replacement party's gold.
- [BASE] Replacement missions show their companion and hero restrictions. The mission command also respects read-only values.
- [BASE] The map editor now uses the active mods and your mod settings of the game you are editing, in its previews and in test play.
- [BASE] The editor's assistant connection now works on mod pages and maps through a few shared commands: read, find, set, add, copy, move, remove and paint. The old map and page commands are gone, so refresh the tool list and update scripts.
- [BASE] An assistant can read a row or map entry to see its values, choices and commands, and preview changes. It can change many at once and undo them in one step.
- [ROM2] An assistant can add shop stock or an inn offer by naming the building.
- [BASE] Switching off the editor's assistant connection closes its window and hides the old address and token.
- [BASE] A mod's creature page in the first game can take all creatures of the second game in one step, even with no map open: the fifth tier of shared ones and all tiers of the others, with weapons and spells.
- [BASE] The Creatures page now edits a creature's weapon, spells and magic skills. Skeletons whose bodies another class draws can be taken too.
- [ROM1] Importing a creature now leaves creatures from required mods and existing picture and sound folders intact.
- [BASE] A mod can bring a spell only the other game has, and mages learn and cast it. The first game can take Ice Missile, Blizzard and Diamond Dust with their casters, books and scrolls; the second takes Fire Sacrifice and Freezing Cloud, without books and scrolls in the shops.
- [ROM1] The card of a person placed on a map now offers the open mod's and required mods' dolls after the game's faces. The card and the map check name a face whose doll is gone.
- [BASE] Adding a doll now skips face numbers used by required mods.
- [ROM1] The picture list shows the new image even when a replacement PNG has the same size.
- [ROM1] Cancelling a picture replacement discards the crop so you can choose a fresh one.
- [ROM1] Copying a spell without a custom icon clears the old custom icon at its destination.
- [ROM1] The import help lists the kinds of items you can copy.
- [ROM1] Importing two entries under the same new name reports the conflict before either is written.
- [BASE] You can enter zero for a spell multiplier. Clearing the box still restores the game default.
- [BASE] Changing a mod setting refreshes the spells that use it, including on undo.
- [BASE] A batch edit now uses the choices available after each change, so reordering a list keeps a default selected by name.
- [BASE] A page edit lists all files it would replace. Confirmation applies only to those edits and that draft.
- [ROM2] Deleting an inn with a high map number also removes its offer.
- [BASE] Unit cards compare the full game values with the map, even when the display shortens a large number.
- [BASE] When choice lists overlap, clicking selects from the list drawn on top.
- [BASE] Painting, resizing and randomizing heights clear the previous save message.
- [BASE] The height report includes slope changes outside the brush outline.
- [BASE] The editor recognizes extended script, text and speaker sections and the extra sections in second-game maps.
- [BASE] The trigger preview skips a saved condition when several entries share its number.
- [BASE] The map script listing explains which party and name links were missing from its run. A second party member can still be found in play.
- [BASE] New map saves keep the building numbers that scripts expect, even very large ones.
- [ROM1] In mission dialogue, naming a mercenary type now shows a living hire of that type when available.
- [BASE] Scenario reports use the same dialogue pages as the game, including mission sections and character presence in the second game.
- [BASE] Loading an extended map with two creatures sharing a number keeps dialogue rewards tied to the right script actions.
- [BASE] On extended maps, a missing companion now counts as zero in the same checks for dialogue replies and triggers.
- [ROM1] On extended maps that count up a script counter, the editor keeps new variables and once-only replies off that counter and reports existing conflicts.
- [ROM1] A teleport trigger moves a large unit to the nearest free spot when the destination overlaps the unit.
- [BASE] When equipment drives mind and reaction below zero in total, the saved sight range keeps the same fraction as the character sheet.
- [BASE] Town descriptions flag unsafe sound and position choices. A repeating draw can no longer freeze the square.
- [BASE] Towns recognize conditional menu buttons and flag instructions that mix two actions.
- [BASE] A mod setting can be marked to change in play, for the whole mod or for each hero, and the game builds its page. Rules can read and change it, and a page can show it as a check box or slider with buttons to change or reset it.
- [BASE] Scripts can add buttons, fill standard windows and show the selected hero or a monster tally in both games.
- [BASE] A mod can add more than three pages to the main menu and more than two to the game menu, including in the editor.
- [BASE] A mod choice given as its label now takes that choice even when the labels are numbers.
- [BASE] Write a combat rule in a script. Check names the mod that supplies it, and the trace shows each decision and the experience gained.
- [BASE] A script can choose a spell and a visible target for a free mage, but is never offered an area spell that would hurt the mage, your units or allies. The mod guide has two complete examples.
- [BASE] A mod's items can name where clothing is worn: gambeson, trousers, cloak, underwear or a place of your own. Update older clothing layer and anchor settings before loading the mod.
- [BASE] On Wear positions in the editor, add clothing places and choose where the fighter and mage draw them.

### For developers

- [BASE] Campaign reports now read maps and look up units using the rules of the detected game.
- [BASE] Tavern screenshots and scripted NPC conversations now find the Talk button even when its caption changes.
- [Starter] Taking a screenshot of the editor choice with only one game installed no longer opens the editor.
