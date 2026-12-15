package game

import (
	"image"
	"image/draw"
	"path/filepath"

	"againrom/pkg/ui"
)

// maxCropSide is the longest side of a picture the editor offers to cut from;
// a larger one is refused as before.
const maxCropSide = 4096

// croppedPicture is the PNG the modder saved from the crop window for the host
// file source: the import reads it in place of the file, once.
type croppedPicture struct {
	source string
	png    []byte
}

// pictureCrop is the answer to a host file of the wrong size for a fixed-size
// picture kind: the request for the crop window, whose Save hands back the
// PNG the import then takes in the file's place. A picture the window cannot
// cut from is refused in the size words, as the loader words it.
func (x *MapInspector) pictureCrop(source string, wrong *wrongPictureSize) error {
	refusal := x.inLanguage(wrong)
	b := wrong.picture.Bounds()
	if b.Dx() > maxCropSide || b.Dy() > maxCropSide {
		return refusal
	}
	pic := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(pic, pic.Bounds(), wrong.picture, b.Min, draw.Src)
	crop := &ui.PictureCrop{Name: filepath.Base(source), Picture: pic, Want: wrong.want, Refusal: refusal,
		Use: func(png []byte) {
			x.cropped = nil
			if png != nil {
				x.cropped = &croppedPicture{source: source, png: png}
			}
		}}
	if !crop.Fits() {
		return refusal
	}
	return crop
}
