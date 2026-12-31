package game

import (
	"errors"
	"image"
	"io/fs"
	"path"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/formats/pal"
	"againrom/pkg/formats/spr16"
	"againrom/pkg/formats/spr256"
	"againrom/pkg/formats/sprpack"
	"againrom/pkg/mod"
	"againrom/pkg/words"
)

// packSheetFolders indexes both halves before either enters the file layer. In
// a mod of a density above 1 it checks the pair alone, by the headers of the
// install's sheets: those frames stay files.
func packSheetFolders(files []mod.InstallFile, first int, installed []byte, read func(string) ([]byte, error), packed map[int][]byte) error {
	f := files[first]
	address := mod.FoldAddress(f.Address)
	ext := path.Ext(address)
	if ext == indexedSheetExt {
		if strings.HasPrefix(address, "graphics/units/") {
			return f.Refusal(words.Refuse("editor.files.err.unitfolder"))
		}
		if strings.HasPrefix(address, "graphics/"+data.ProjectilePrefix) {
			return f.Refusal(words.Refuse("editor.files.err.projectilefolder"))
		}
	}
	dense, layout := f.Density > 1, sheetReader(sheetLayout)
	if dense {
		layout = openedLayout
	}
	shape, err := installedSheetLayout(address, ext, installed, layout)
	if err != nil {
		return f.Refusal(err)
	}
	sizes := shape.sizes
	if len(sizes) == 0 {
		return f.Refusal(words.Refuse("editor.files.err.emptysheet"))
	}
	if ext == indexedSheetExt && !shape.own {
		return f.Refusal(words.Refuse("editor.files.err.externalpalette"))
	}
	images, err := folderPictures(f, sizes)
	if err != nil {
		return err
	}
	if ext == coverageSheetExt && !dense {
		sheet, err := sprpack.Coverage(images)
		if err != nil {
			return packingRefusal(err, []mod.InstallFile{f}, len(sizes))
		}
		packed[first], err = spr16.EncodeA(sheet)
		if err != nil {
			return f.Refusal(words.Refuse("editor.files.err.encode", err))
		}
		return nil
	}

	group := []int{first}
	folders := []mod.InstallFile{f}
	seen := map[string]bool{address: true}
	for i := 0; i < len(group); i++ {
		base, edge := data.SheetNeighbours(mod.FoldAddress(folders[i].Address))
		for _, other := range []string{base, edge} {
			if other == "" || seen[other] {
				continue
			}
			seen[other] = true
			body, err := read(other)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return f.Refusal(words.Refuse("editor.files.err.installsheet", err))
			}
			half, err := layout(other, ext, body)
			if err != nil || len(half.sizes) != len(sizes) {
				continue
			}
			j := slices.IndexFunc(files, func(x mod.InstallFile) bool { return x.Mod == f.Mod && mod.FoldAddress(x.Address) == other })
			if j < 0 {
				return f.Refusal(words.Refuse("editor.files.err.pairfolder", other))
			}
			if !files[j].Folder() {
				return f.Refusal(words.Refuse("editor.files.err.pairnative", other, files[j].File))
			}
			if !half.own {
				return files[j].Refusal(words.Refuse("editor.files.err.externalpalette"))
			}
			more, err := folderPictures(files[j], half.sizes)
			if err != nil {
				return err
			}
			group = append(group, j)
			folders = append(folders, files[j])
			images = append(images, more...)
		}
	}
	if dense {
		return nil
	}
	sheet, err := sprpack.Indexed(images)
	if err != nil {
		return packingRefusal(err, folders, len(sizes))
	}
	for i, j := range group {
		part := *sheet
		part.Frames = sheet.Frames[i*len(sizes) : (i+1)*len(sizes)]
		packed[j], err = spr256.Encode(&part)
		if err != nil {
			return files[j].Refusal(words.Refuse("editor.files.err.encode", err))
		}
	}
	return nil
}

// checkFrameNames refuses a folder that lacks one of count frames or holds
// another.
func checkFrameNames(f mod.InstallFile, count int) error {
	held := f.FrameNumbers()
	for i := range count {
		if i >= len(held) || held[i] != i {
			return words.Refuse("editor.files.err.missingframe", sprpack.FrameName(i), len(held), count)
		}
	}
	if len(held) > count {
		return words.Refuse("editor.files.err.extraframe", sprpack.FrameName(held[count]), len(held), count)
	}
	return nil
}

// frameRefusal names frame i, whose picture err refuses.
func frameRefusal(i int, err error) error {
	var why *words.Refusal
	if !errors.As(err, &why) {
		return words.Refuse("editor.files.err.framepng", sprpack.FrameName(i))
	}
	return words.Refuse("editor.files.err.drawing", sprpack.FrameName(i), why)
}

// folderPictures decodes the frames of f, none in a dense mod.
func folderPictures(f mod.InstallFile, sizes []image.Point) ([]image.Image, error) {
	if f.Density > 1 {
		return nil, nil
	}
	if err := checkFrameNames(f, len(sizes)); err != nil {
		return nil, f.Refusal(err)
	}
	out := make([]image.Image, len(sizes))
	for i, size := range sizes {
		img, err := decodeModPicture(f.Frames[i], replacementSize(size, 1))
		if err != nil {
			return nil, f.Refusal(frameRefusal(i, err))
		}
		out[i] = img
	}
	return out, nil
}

func packingRefusal(err error, folders []mod.InstallFile, count int) error {
	switch e := err.(type) {
	case *sprpack.PixelError:
		f, name := folders[e.Frame/count], sprpack.FrameName(e.Frame%count)
		if e.A != 65535 {
			a, limit := e.A, uint32(65535)
			if a%257 == 0 {
				a, limit = a/257, 255
			}
			return f.Refusal(words.Refuse("editor.files.err.framealpha", name, e.X, e.Y, a, limit))
		}
		return f.Refusal(words.Refuse("editor.files.err.framecolour", name, e.X, e.Y, e.R, e.G, e.B))
	case *sprpack.Overflow:
		f := folders[e.Frame/count]
		var names []string
		for _, folder := range folders {
			names = append(names, folder.File)
		}
		return f.Refusal(words.Refuse("editor.files.err.framecolours", sprpack.FrameName(e.Frame%count), e.X, e.Y, strings.Join(names, ", "), e.Count, pal.EntryCount))
	}
	return folders[0].Refusal(words.Refuse("editor.files.err.encode", err))
}
