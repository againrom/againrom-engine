# Spec — a player can see that he can fight

**Intensity: spec-anchored / static. Terrain: brownfield** for the map screen's arming path and the
front-end's input snapshot, which both ship today, and **greenfield** for the pointer, the marker
and the cursor load.

An attack order works and is invisible. The mode is raised by a letter key nothing on screen names,
the pointer never changes, nothing marks what a press would hit, and the only statement of the mode
is one row of a diagnostic box that also carries a frame rate and a world digest. The player is
being asked to know.

The attack key arms the attack cursor for one click. On a unit the click orders an attack.
On a building it sends every selected unit to the clicked cell. With no armed order,
Ctrl changes the cursor according to the selection and target.

It changes nothing about what an attack IS. The order, the seam, the victim rule, the approach and
the blow are 0075's and 0064's and are untouched here.

## Functional requirements

- **FR-1 — Ctrl changes the mission pointer while held.**
  With owned units selected, Ctrl over ground or a sack shows swarm. Over a hostile unit it
  shows attack in the first game and swarm in the second. A hostile structure gives select.
  Other units and structures give attack. The left release uses the same cursor rules.

- **FR-2 — the mode does not survive the window losing focus.**
  An unfocused frame clears the map modifiers and cancels an armed attack.

- **FR-3 — while the mode is up, the pointer IS the attack pointer.**
  The map screen draws an attack pointer at the cursor, and the system pointer is hidden underneath
  it, so exactly one pointer is on screen at a time. When the mode is down the system pointer is
  visible and nothing is drawn at the cursor.

  It is drawn OVER everything the map screen composes — terrain, art, every overlay, the route
  strokes, the unit panel and the debug readout — because a pointer that a box can cover is a
  pointer the player loses.

  An armed attack shows attack over both units and ground. Over empty ground it gives a
  plain move. Ctrl alone over that ground gives a swarm order with owned units selected.

- **FR-4 — the attack pointer is the GAME'S OWN ART when the front-end was given it, and an
  authored mark when it was not.**
  The tier that owns the install reads the attack cursor's art from the graphics archive, resolves
  its pixels, and hands the map screen ONE picture and nothing else — no archive handle, no frame
  set, no animation. The map screen holds a picture or holds none, and cannot tell where one came
  from.
  - A picture is drawn with its top-left corner at the cursor.
  - No picture is an authored mark drawn at the cursor instead. It is OURS, it asserts nothing about
    the original, and its function is that an install this build cannot read the art out of still
    shows the mode.

  A resolved pixel takes its colour from the file's own palette and its coverage from the pixel's
  own four-bit level, at `(level + 1)` parts in 16; an unpainted pixel is fully transparent. Art
  that fails to load is REPORTED and is not a failure of the map: the mission opens, and the
  authored mark is what the player sees.

- **FR-5 — the unit a press would name is MARKED.**
  While the mode is up, the map screen outlines the unit a consuming press made at the current
  cursor would name as the victim — the same hit test, the same lowest-id tie rule and the same
  refusal of a dead unit that the press itself uses, so what is outlined and what would be attacked
  cannot come apart. It marks at most one unit, and it marks none when the cursor names none.
  The marker is OURS. Nothing decoded describes one.

- **FR-6 — An armed order takes precedence over Ctrl.**
  A and the Attack button require an owned selection. A click spends the armed order.
  Ctrl follows the current key level and arms no order.

- **FR-7 — A popup cancels an armed attack.**
  The popup takes the gesture. Its first frame keeps the last pointer and the next shows default.
  The first map frame reads Ctrl, Alt and Shift afresh. The attack stays cancelled.

- **FR-8 — nothing else changes.** The unarmed secondary press, the armed press's two outcomes, the
  selecting tap, the box and its modifier, the two blow keys, the cadence keys, the notice, the unit
  panel, the debug readout's contents and every seam answer exactly as they do today. `pkg/ui` still
  names no simulation type, no simulation state is reached, and the world's byte form and its
  version are untouched.

## Acceptance criteria

- **AC-1** Holding Ctrl over ground with owned units selected shows swarm. Releasing it restores move.
- **AC-2** Ctrl over ground with no selection or a foreign selection leaves the default pointer.
- **AC-3** Repeated Ctrl clicks on another owned unit issue an attack per selected unit each time.
- **AC-4** Losing focus clears the armed attack and the map modifiers.
- **AC-5** With the mode up and a picture supplied, the frame draws that picture at the cursor and
  nothing else at the cursor; with the mode up and no picture, it draws the authored mark; with the
  mode down it draws neither.
- **AC-6** The system pointer is hidden exactly on the frames the attack pointer is drawn on, and
  visible on every other.
- **AC-7** A `.16a` stream carrying a known palette and known literal words resolves to the palette
  colour at coverage `(level+1)/16`, an unpainted cell to fully transparent, and a stream that will
  not decode yields an error and no picture.
- **AC-8** With the mode up and the cursor over a drawn unit, that unit is marked; where two drawn
  rectangles hold the cursor the marked unit is the lower id, and it is the id a press at that point
  would name; a dead unit under the cursor is not marked; with the cursor over no unit, and with the
  mode down, nothing is marked.
- **AC-9** Hold Ctrl over open ground with an owned unit selected. Open a popup with or without
  an attack armed. The first frame keeps the attack or swarm pointer and the next shows default.
  Press under the popup and release on the first map frame with Ctrl still held. The pointer
  shows swarm, the attack stays cancelled and the release gives no order.
- **AC-10** A arms an attack over an owned selection. A click spends it even with Ctrl held.
- **AC-11** A front-end whose install has no readable cursor art still opens its mission, reports
  the reason, and shows the authored mark when the mode is up.
- **AC-12** The developer viewer — the one built with no front-end around it — draws no attack
  pointer and no marker under any input, and its frame is unchanged.

## Properties

- **P-1** `pkg/ui` imports the render tier and no other, and names no simulation type; what crosses
  into it for the pointer is one picture.
- **P-2** The attack mode and the readout report only an attack armed by the key or panel.
- **P-3** The world's field set, its byte form and its version are unchanged by this story, and no
  hashed simulation state is reached.
- **P-4** The full local gate is clean: build, vet, gofmt, the whole test suite, and the three repo
  scripts.

## Out of scope

Retaliation, autonomous unit behaviour, Shift selection, the command panel, cursor animation
and the other readout fields.
