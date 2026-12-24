# Your first mod

[Русский](FIRST-MOD.ru.md)

You make a mod with a sword of your own, a soldier who carries it, and the map
from [Your first map](FIRST-MAP.md). Then you send it to a friend. The lesson is
for the first game. The last section says what differs in the second.

A map is one file. A mod is a folder that holds maps, missions, items and texts.
The game itself is never changed: a mod that is switched off leaves no trace.

The editor has two modes, switched by two buttons under the top bar or by W:

- **Map mode** shows the map: ground, units, triggers.
- **Mod mode** shows the pages of the mod: missions, items and the rest.

## An empty mod

1. In the starter select the game and press **Map editor**.
2. On the start page press **New mod...** in the **Mod** column.
3. The form **Mod** opens under the start page. Click the edge of it that shows
   below; it comes to the front.
4. Type `goblin-road` in **Mod ID**. The ID is the name of the folder: small Latin
   letters, digits and hyphens.
5. Type `Goblins on the road` in **Mod name** and press **Create mod**.

The mod is a folder `goblin-road` in the starter's mods folder. The editor stands
in **Mod mode**, on the page **Missions**.

## Put the map in

1. Press **File**, then **Open...**, and open your `goblins.alm`. The mod closes;
   it is already saved.
2. Press **Add to a mod...** in the row under the top bar. If the button is not
   there, the map has unsaved changes: save it, or take the same line from the
   **File** menu.
3. Choose your mod and press **Add**.

The mod now holds a copy, and this copy is the open map. Your first file stays as
it was.

## Make the map a mission

1. Press **Mod mode** and open the page **Missions**.
2. Under **Maps of the mod** the map stands as not used. Press **Replace a
   mission...** in its row.
3. The window **Mission to replace** offers 10, the first mission of a new game.
   Press OK. The game's own mission 10 comes back when the mod is off.
4. Type `Goblins on the road` in **Name (EN)** on the right.

**Add as a new mission** in the same row keeps all missions of the game and adds
yours after one of them. Then a player has to reach that place first.

## A sword with a spell

1. Open the page **Items** and press **New finished thing**.
2. Type `Burning sword` in **Name (EN)**.
3. Choose **Iron Short Sword** in **Item**. You can type a part of the name to
   find it.
4. Type `Fire Arrow` in **Spell**. The names of spells are English here in every
   language of the game.
5. **Spell power** now holds 1. Erase it and type `20`.
6. Press **Save mod**.

## A soldier who carries it

1. Press **Map mode**, then **Units** at the top.
2. Leave **Player** at **1: Self**: the soldier fights on your side.
3. Under the heading **Humans** press the second picture, a man with a sword.
   Click on the road beside the start place. Press Esc.
4. Click the soldier on the map. His window opens. Press **Details**.
5. Find **Weapon** under **Equipment**, open its list, type `Burn` and press
   Enter.
6. Press **Apply**. Press **File**, then **Save mod (Ctrl+Alt+S)**.

Set **Player** to **2: Enemy** to give the sword to an enemy instead.

## Try it

1. Look at **Report** in the **Map** window: 0 errors.
2. Press F5 and then **Start**. The game starts with your mod. Make a hero; the
   mission begins at once, with the soldier beside him.

A message in red or the word error names the page or the file and the line. Mend
that place, save and press F5 again. The game does not start with a mod that has
an error.

## Switch it on in the starter

1. Close the editor and look at **Mods** in the starter. Press **Rescan** if the
   mod is not in the list.
2. Tick `goblin-road`. Red words in its row say why a mod does not fit.
3. Press **Check**. It says **check passed** or names the mistake.
4. Press **Play** and start a new game. Or choose the mission under **Missions**
   and press **Start mission**.

A save remembers its mods. Give your friend a save only together with the mod.

## Send it to a friend

1. In the editor press **Mod mode**, page **Missions**, then **Publish**.
2. One file `mod-goblin-road.res` appears in the **Publish folder**; the line under
   **Notes** shows its full path.
3. Send this file. Your friend needs AgainROM and the same game.
4. He puts the file into the folder `mods` beside his starter, presses **Rescan**,
   ticks the mod and presses **Play**.

Keep the published file out of your own mods folder: your folder `goblin-road` is
there, and one mod must not lie there twice.

Before you send a new version, raise **Version** on the page **Missions** and
publish again.

## In the second game

- Open the editor with the second game selected. **Applies to** on the page
  **Missions** then names that game.
- A finished thing, its spell and the soldier's weapon are made the same way.
- Missions stand as places on the world map, and towns hand some of them out. See
  [Missions in the second game](MODS.md#missions-in-the-second-game).
- F5 offers the hero alone, with no companions.

## Further

[MODS.md](MODS.md) is the whole reference. Every page of **Mod mode** has a **?**
button that explains its fields.
