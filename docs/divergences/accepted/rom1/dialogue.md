# Divergences: dialogue

State: accepted, open to change. Game: first game. Row format: `docs/divergences/README.md`.

| ID | Subsystem | Owner directive | ROM1 behaviour (claims) | Implemented behaviour | Type | Reason | Revisit condition | Status |
|---|---|---|---|---|---|---|---|---|
| DIV-1256 | movie audio / a frame that comes late | Play the pulled audio in step with the frame that decoded it, without inventing a resynchronisation or throttling mechanism the claims do not state | `VIDEO-073`, `VIDEO-081` (High / Medium / Unknown): with a track open the frame wait follows the sound position. `VIDEO-114` (High / Medium): a frame whose sound is half a second or more past the frame's target is not decoded; the picture before it stays | A frame waits until the played bytes plus 8 reach its share of the track; the timer paces without a track. A frame half a second or more behind the played bytes shows the picture before it. The decoder still reads that frame, so the next shown picture is whole. The played position runs ahead of the ear by the player's 40 ms buffer | DEVIATION | The pacing and the skip are the original's. The original does not decode a skipped frame; what its picture then holds is in no claim | A claim on the picture of the first frame shown after a skip | OPEN |
