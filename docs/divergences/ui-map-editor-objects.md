# Divergences -- UI map editor object brush

1 row(s). Part of the split described in `docs/DIVERGENCES.md`: read that file first for what a row means, what each column holds, and how a row is found.

## Authored where research is silent

No claim answers the question, so the implementation authored one.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-5752 | editor / the type-3 byte a second-game object brush paints, and a move or paste of type-3 bytes | Owner: one brush named «блокировка»; no raw number 1..209 is shown or chosen | `R2-ENGINE-2291` (High / Medium): the terrain build and the server read every nonzero type-3 byte alike, as a blocked cell; the installed planes hold 0 or one of 191 values from 1 to 209 (`R2-ASSET-261`) | The object brush on a second-game map offers clearing and «блокировка», which writes 1; another value is refused with `editor.map.secondobjects`. A type-3 record reads «блокировка» with one detail line and no number, moves with its own byte and deletes to 0, except that a move from or onto a cell in the 8-cell edge ring, and a delete there, is refused with the brush's edge-ring line, because the paste writes no object byte in the ring. An area move and a paste carry each object byte as it stands | UNKNOWN | No read tells one nonzero value from another; 1 is the least of them | A read that tells two nonzero type-3 values apart | OPEN |
