# A picture of the wrong size opens a crop window in the editor

## Result

When a modder picks a picture that is not the size its place takes, the editor opens a crop window instead of
a refusal. The window shows the picture whole, with a frame of the needed shape that the modder moves by
dragging and sizes by its corners, and a live preview of the cut at the size it is saved. Save writes the cut,
scaled to exactly that size, as the PNG the import would have copied into the mod. A picture of the right size
imports as before; a file that is not a picture is still refused.

## Authority

- Owner: «такой ошибки быть не должно, нужно чтобы был предпросмотр картинки и окошко вида 72х96, которое можно
  растянуть и переместить. так можно вырезать красиво 72х96 и сохранить этот png».

## Rules

1. When a picked picture's size is not the size its place takes, the crop window opens and nothing is refused.
2. When the frame is dragged or sized, it keeps the shape of the needed size and never leaves the picture.
3. When Save is pressed, the mod gets a PNG of the needed size cut from the frame, as a right-sized import.
4. When the window is cancelled, nothing is written.
5. When the picture is the right size, it imports with no window; a file that is not a picture is refused.
6. The speaker picture and the spell icon share the window; the spell icon's frame is square.

## Code

| kind | its one builder | change |
|---|---|---|
| fixed-size picture import | `decodeFixedPicture` in `pkg/game/modspeakers.go` | its size refusal carries the picture and the size |
| crop window | `promptSpec` question builder in `pkg/ui` | prompt kind with a canvas, a frame and two buttons |
| picture scaling | `catmullrom.Resample` | scales the preview and the saved cut |

## Proof

| test | rules |
|---|---|
| `TestPictureCropWritesTheFrameAtTheTargetSize` | 3 |
| `TestPictureCropFrameKeepsItsShapeInsideThePicture` | 2 |
| `TestSpeakerFaceIsTheImport` | 1, 3, 4, 5, 6 |
| `TestImportRefusesWhatTheKindsLoaderRefuses` | 5 |

Release tests at the release: none.

## Open debt

- none
