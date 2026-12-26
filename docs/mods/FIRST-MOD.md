# Your first mod

[Русский](FIRST-MOD.ru.md)

You make a mod with a sword of your own, a soldier who carries it, and the map
from [Your first map](FIRST-MAP.md). Then you send it to a friend. The lesson is
for the first game. The last section says what differs in the second.

Keep `goblins.alm` and its `goblins.text` folder together. A mod is a folder
that holds maps, missions, items and texts.
The game itself is never changed: a mod that is switched off leaves no trace.

The editor has two modes, switched by two buttons under the top bar or by W:

- **Map mode** shows the map: ground, units, triggers.
- **Mod mode** shows the mod: its maps, items and the rest.

## An empty mod

1. In the starter press **Editor** and, if it asks, click your game.
2. On the start page press **New mod...** in the **Mod** column.
3. Type `goblin-road` in **Mod ID**. The ID is the name of the folder: small Latin
   letters, digits and hyphens.
4. Type `Goblins on the road` in **Mod name** and press **Create mod**.

The mod is a folder `goblin-road` in the starter's mods folder. The editor stands
in **Mod mode**, on the page **About the mod**.

## Put the map in

1. Press **File**, then **Open...**, and open your `goblins.alm`. The mod closes;
   it is already saved.
2. Press **Add to a mod...** in the row under the top bar.
3. Choose your mod and press **Add**.

The mod now holds a copy, and this copy is the open map. Your first file stays as
it was.

## Make the map a mission

1. Press **Mod mode**. The list at the left holds the maps of the mod under
   **Maps**. Press the row `goblins.alm, no mission` once.
2. In **When this map is played** choose **Instead of the game's mission**. Below
   stands 10, the first mission of a new game. The game's own mission 10 comes
   back when the mod is off.
3. Under **What the player reads** type `Goblins on the road` in **Name (EN)**.

The answer **After mission** keeps all missions of the game and adds yours after
one of them. Then a player has to reach that place first.

## A sword with a spell

1. Open the page **Items** and press **New finished thing**.
2. Type `Burning sword` in **Name (EN)**.
3. Choose **Iron Short Sword** in **Item**. You can type a part of the name to
   find it.
4. Choose **Fire Arrow** in **Spell**.
5. Type `20` in **Spell power**.
6. Press **Save mod**.

## A soldier who carries it

1. Press **Map mode**, then **Units** at the top.
2. Set **Player** to **1: Self**: the soldier fights on your side.
3. Under the heading **Humans** press the second picture, a man with a sword.
   Click on the road beside the start place. Press Esc.
4. Click the soldier on the map. His window opens. Press **Details**.
5. Find **Weapon** under **Equipment**, open its list, type `Burn` and press
   Enter.
6. Press **Apply**. Press **File**, then **Save mod (Ctrl+Alt+S)**.

To give the sword to an enemy instead, leave **2: Enemy** in **Player**.

## Try it

1. Look at **Report** in the **Map** window: 0 errors.
2. Press F5. Choose **Standard** for the party, then press **Start**.
   Make a hero. The mission begins with the soldier beside him.

Read any warnings before playing. F5 can leave broken rows out of its test
copy. Check the full mod in the starter before sharing it.

## Switch it on in the starter

1. Close the editor and open **Modules** in the starter. Press **rescan** if the
   mod is not in the list of your game.
2. Tick `goblin-road`. Red words in its row say why a mod does not fit.
3. Press **check**. It says **check passed** or names the mistake.
4. Click the logo of the game and start a new game. Or choose the mission on the
   **Missions** page and press **start mission**.

A save remembers its mods. Give your friend a save only together with the mod.

## Send it to a friend

1. Reopen `goblin-road` in the editor. In **Mod mode** choose **About the
   mod**, then **Publish**.
2. One file `mod-goblin-road.res` appears in the **Publish folder**; the line under
   **Notes** shows its full path.
3. Send this file. Your friend needs AgainROM and the same game.
4. He puts the file in the mods folder shown in his starter (by default
   `mods` beside it), presses **rescan**, ticks the mod and clicks the game.

Keep the published file out of your own mods folder: your folder `goblin-road` is
there, and one mod must not lie there twice.

Before you send a new version, raise **Version** on the page **About the mod** and
publish again.

## In the second game

- Open the editor with the second game selected. **Applies to** on the page
  **About the mod** then names that game.
- A finished thing, its spell and the soldier's weapon are made the same way.
- Missions stand as places on the world map, and towns hand some of them out. See
  [Missions in the second game](MODS.md#missions-in-the-second-game).
- F5 offers the hero alone, with no companions.

## Further

[MODS.md](MODS.md) is the whole reference. Every page of **Mod mode** has a **?**
button that explains its fields.
