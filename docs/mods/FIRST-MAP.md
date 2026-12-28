# Your first map

[Русский](FIRST-MAP.ru.md)

You make a small map: a road, a house, a few trees and three goblins. The map
is won when the goblins are dead. The lesson is for the first game. The last
section says what differs in the second.

## Open the editor

1. Run the starter and press **Editor**.
2. The editor opens empty.
   File lists Last maps and Last mods. W opens a mod without choosing a map
   unless the current map belongs to it.

Good to know:

- Ctrl+Z takes the last change back. F1 lists all keys.
- You can drag a window aside by its title, or close it with the x.
- Esc puts down what you hold: a brush, a unit, a building.

## New map

1. Choose **File** then **Create new map** and click your game. If the editor
   does not know its folder, choose the folder there.
2. Type `48x48` in **New map size** and press Enter. Each side is 32 to 256 and
   divides by 8.
3. In **New map mode** leave the height and the land as they are and press
   **Single-player**.

The **Map** panel stays as you left it. The bright square is the part of the map
where play goes on. Put everything inside it.

4. Click **Map** on the top bar. Press the **Name** row, type `Goblins on the road` and
   press Enter.

The **Victory** row is red: **nothing wins this map: it is endless**. You will
mend this below.

## The road

1. Press the **Terrain brush** button above the map, or the T key.
2. In the **Terrain** window press the picture of **Road**. Rest the pointer on a
   picture to read its name.
3. Press **-** beside **Size** once.
4. Hold the left button and draw a road from the lower left corner of the bright
   square to the upper right one.

## Trees and a house

1. Press **Trees** at the top. The tool **Forest** is chosen.
2. Press two pictures of trees: this ticks them.
3. Press **Dense** and click beside the road. Nothing grew? Click again: the brush
   leaves some cells empty.
4. Press **Structures** at the top and choose a house. Click on the grass beside
   the road. Press Esc.

## Three enemies

1. Press **Units** at the top.
2. **Player** stands on **2: Enemy**: what you place now belongs to the enemy.
3. Find the heading **Goblins** and press the first picture: the weakest goblin.
4. Click three cells of the road, about five cells apart. Goblins that stand
   together attack together, and a new hero falls to them.
5. Press Esc.

With no tool active, click a unit to select it. Double-click or right-click to open
the small window. Apply saves the edit to the map. Details shows all fields
and Compact returns to the small window.

Ctrl and left click turn the unit one step clockwise. Ctrl and right click
turn it back. Click a selected unit this way to turn all selected units.
Ctrl+Z undoes the whole turn.

## The player's place

1. Press **Scripts** at the top, then **Drop zones (D)**.
2. The crossed square in the middle of the map is the place where the party
   starts. Drag it to the lower end of the road, away from the goblins.

## A message at the start

A trigger is a rule: when something is so, do something.

1. In the **Scripts** window press **New trigger**, or press F4.
2. Type `Start` in **Name**.
3. Press **Add condition** and choose **Always (at the start)** in **Condition**.
4. Press **Add action** and choose **Start dialog** in **Action**.
5. Press **Configure** beside it. Type `Three goblins hold the road. Drive them
   off.` and press **Apply**.

## The objective

1. Press F4 again. Type `Victory` in **Name**.
2. Press **Add condition** and choose **Units a player has**.
3. Set **Player** to **Player 2: Enemy**. Leave **Count** at 0 and **Comparison**
   at **equals**.
4. Press **Add action**, choose **Win the mission** and press **Apply**.
5. Press **Map** at the top, then the **Briefing** row. Type `Drive the three
   goblins off the road.` and press Enter. The player reads this text among his
   tasks.

## Check the map

Look at two rows of the **Map** window:

- **Victory** says **the trigger 'Victory' wins the map**.
- **Report** says **0 errors, 0 warnings**.

If the report found something, press R and read the lines. Press a line: the
editor shows the place on the map or the trigger it speaks of.

- A warning lets you play. Read it all the same: it often names a forgotten step.
- An error stops the test play. Mend the place and look at the report again.
- **nothing wins this map** means that no trigger has the action **Win the
  mission**, or that you did not press **Apply**.

## Save

1. Press **File**, then **Save (Ctrl+S)**.
2. Name the file `goblins.alm` in the folder the window offers. The editor does
   not save into the folder of the game.

The texts lie in the folder `goblins.text` beside the map. Move and copy both
together.

## Play

1. Press F5, or **File**, then **Test play (F5)**.
2. The window **Test play party** asks who plays. Leave the tick on **Hero** and
   press **Start**.
3. The game opens on your map and shows your message. Take the goblins one by one.
   When the last one falls, the mission is won.
4. Close the game. The editor is still open: change something and press F5 again.

F5 plays the map as you see it, saved or not.

The starter plays a map as a mission of a mod. [Your first mod](FIRST-MOD.md)
shows how, with this same map.

## In the second game

The ground, trees, buildings, units, the start place, saving and F5 work the same
way. This differs:

- The start message is the action **Show event text** with a number, for example
  1. Press **Apply**, close the window, press X, enter the page `event1` and write
  its text.
- The briefing is a page of the same mission text.
- The condition of the victory is called **Units a player has, living or
  unconscious**.
- F5 offers the hero alone, with no companions.
- The report names the rules it does not run on a map of this game. Nothing has
  to be changed for them.

The whole reference is [MODS.md](MODS.md).
