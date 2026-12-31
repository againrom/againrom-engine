package game

import (
	"fmt"
	"image"
	"image/draw"
	"strings"

	"againrom/pkg/formats/textinput"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// The campaign documents panel's install-backed inputs (B3, MENU-DOC-009,
// MISSION-DOC-021, TEXT-API-007, SPR16A-FONT-018): the panel's eleven
// bitmaps and the per-element picture, named by the documents manifest of
// the screen art description; the per-element text; and font4.

// docTextPrefix is MISSION-DOC-021's text format string with the value
// removed: kind 1 formats `main\text\Docs\%d.txt`.
const docTextPrefix = mainPrefix + "text/docs/"

// LoadDocumentPanelArt resolves the documents panel's eleven bitmaps from
// the documents manifest of description d. MENU-DOC-009 gives each control's
// hit rectangle as equal to its bitmap, so each is held to its size.
//
// Cosmetic on LoadTipPanelArt's own rule: a missing or mis-sized node carries
// its own address in the returned error, and the front end then installs no
// panel art at all rather than making the game unusable.
func LoadDocumentPanelArt(src terrain.EntrySource, d *Screens) (*ui.DocumentPanelArt, error) {
	set, err := loadScreen(src, d, "documents")
	if err != nil {
		return nil, err
	}
	a := &ui.DocumentPanelArt{Sheet: rgbaOf(set.Picture("sheet"))}
	for i := range a.Left {
		a.Left[i] = rgbaOf(set.Picture(fmt.Sprintf("left/%d", i)))
		a.Right[i] = rgbaOf(set.Picture(fmt.Sprintf("right/%d", i)))
	}
	for i := range a.OK {
		a.OK[i] = rgbaOf(set.Picture(fmt.Sprintf("ok/%d", i)))
	}
	return a, nil
}

// TEXT-API-007
const DocumentFont = "font4"

// DocumentPicturePath and DocumentTextPath are MISSION-DOC-021's two
// per-element addresses, the element's own value formatted into the path;
// the picture's is the bound page entry of description d's documents
// manifest.
func DocumentPicturePath(d *Screens, v int) string {
	for _, e := range d.Art("documents") {
		if e.Name == "page" {
			return fmt.Sprintf(e.Key, v)
		}
	}
	return ""
}
func DocumentTextPath(v int) string { return fmt.Sprintf("%s%d.txt", docTextPrefix, v) }

// LoadDocumentPage resolves one collection element to what the panel draws.
//
// A PICTURE IS NOT RESIZED and a text is not split. The picture is handed
// over at its natural size, which for the one shipped picture is 464x344
// against a 456-px document rectangle, and the text is read whole by the
// same reader every other install text in this tree goes through
// (ReadShopTip's own header: MISSION-DOC-021 decodes that reader). Wrapping
// happens in pkg/ui, where the font is.
//
// AN UNRESOLVABLE ELEMENT ANSWERS false AND IS DROPPED, not drawn as an empty
// page: a value naming no shipped file is not a page the player can be shown,
// and a blank sheet in the middle of the collection is worse than one fewer
// element. The five values the shipped campaign registry carries resolve 5/5
// on both roots (MISSION-DOC-021), so this arm is reached by authored content
// alone.
func LoadDocumentPage(src terrain.EntrySource, screens *Screens, d Document, code TextCode) (ui.DocumentPage, bool) {
	if src == nil {
		return ui.DocumentPage{}, false
	}
	if d.Kind == DocumentPicture {
		frames, err := screenArtOf(src).Bind("documents", screens.Art("documents"), "page", d.Value)
		if err != nil || len(frames) == 0 {
			return ui.DocumentPage{}, false
		}
		return ui.DocumentPage{Picture: rgbaOf(frames[0])}, true
	}
	s, ok := ReadShopTip(src, DocumentTextPath(d.Value), code)
	if !ok || s == "" {
		return ui.DocumentPage{}, false
	}
	return ui.DocumentPage{Text: s}, true
}

// documentSource is the front end's ui.DocumentSource: the collection the town
// carries, resolved to pages against the archives.
//
// IT HOLDS THE FRONT END AND NOT A SLICE, which is the whole point of the seam
// (ui.DocumentSource's own header): the collection grows as the campaign
// advances, and a value captured when the application was assembled would show
// the campaign as it stood then.
type documentSource struct{ f *FrontEnd }

// Documents resolves the town's collection, in the order it was granted, and
// drops every element that does not resolve.
func (s documentSource) Documents() []ui.DocumentPage {
	if s.f == nil || s.f.Town == nil || s.f.Archives == nil {
		return nil
	}
	list := s.f.Town.Documents()
	if len(list) == 0 {
		return nil
	}
	out := make([]ui.DocumentPage, 0, len(list))
	for _, d := range list {
		if page, ok := LoadDocumentPage(s.f.Archives.artSource(), ScreensDescription(s.f.profile()), d, s.f.textCode()); ok {
			out = append(out, page)
		}
	}
	return out
}

// liveRegister resolves the opened folder against the playing mod.
func (s documentSource) liveRegister(register int32) (mod.DocumentRegister, []sim.DocumentRegister, bool) {
	if s.f == nil || s.f.live == nil || s.f.live.world == nil || s.f.Table == nil {
		return mod.DocumentRegister{}, nil, false
	}
	live := s.f.live.world.DocumentRegisters()
	for _, r := range live {
		if r.ID != register {
			continue
		}
		folder, ok := mapload.Folder(s.f.Table, "", 0, r.Code)
		if !ok {
			break
		}
		decl, ok := s.f.Table.Mods.Documents.Register(folder.Mod, register)
		return decl, live, ok
	}
	return mod.DocumentRegister{}, nil, false
}

// RegisterDocuments is the pages of a mod register's folder: the entries it
// holds, in the register's order, a text in the install's alphabet or a
// picture at its natural size. The launch refuses an entry with no page.
func (s documentSource) RegisterDocuments(register int32) []ui.DocumentPage {
	folder, registers, ok := s.liveRegister(register)
	if !ok {
		return nil
	}
	owner, number, ok := folder.SourceRegister()
	if !ok {
		return nil
	}
	if number == 0 {
		return s.Documents()
	}
	decl := folder
	if folder.Source != "" {
		decl, ok = s.f.Table.Mods.Documents.Register(owner, number)
		if !ok {
			return nil
		}
		if owner != folder.Mod {
			registers = s.f.Town.modRegisters()[owner]
		}
	}
	var held []int32
	for _, r := range registers {
		if r.ID == number {
			held = r.Held
			break
		}
	}
	var out []ui.DocumentPage
	for _, id := range held {
		e, ok := decl.Entry(id)
		if !ok {
			continue
		}
		if page, err := entryPage(e, s.f.textSelector()); err == nil {
			out = append(out, page)
		}
	}
	return out
}

// entryPage is the page entry e draws, or the reason no page can show it. A
// line break of a text is the panel's paragraph break, and the clear pixels of
// a picture show the sheet.
func entryPage(e mod.DocumentEntry, selector int) (ui.DocumentPage, error) {
	if e.PictureBytes != nil {
		img, err := modPictureRGBA(e.PictureBytes, plainPictureRule)
		if err != nil {
			return ui.DocumentPage{}, fmt.Errorf("picture %q: %v", e.Picture, err)
		}
		return ui.DocumentPage{Picture: img, Over: true, Entry: e.ID}, nil
	}
	// Panels draw the install's byte alphabet, not UTF-8.
	lines := strings.Split(strings.ReplaceAll(e.Text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		shown, err := textinput.EncodeText(plainForm(line), selector, textinput.Refuse)
		if err != nil {
			return ui.DocumentPage{}, fmt.Errorf("text %q cannot be drawn by this install: %v", e.TextKey, err)
		}
		lines[i] = shown
	}
	return ui.DocumentPage{Text: strings.Join(lines, "\r\n"), Entry: e.ID}, nil
}

// RegisterArt is the art the panel of a mod register's folder draws: the
// game's, with the folder's own look over it.
func (s documentSource) RegisterArt(register int32) *ui.DocumentPanelArt {
	stock := s.f.documentArt()
	if folder, _, ok := s.liveRegister(register); ok && stock != nil {
		return lookArt(stock, folder)
	}
	return stock
}

// documentLookRule is the rule of picture k of a register's look: the size
// of the panel, or of the control, whose bitmap is what the player clicks.
func documentLookRule(k int) modPictureRule {
	r := modPictureRule{size: sizeExact, notPNG: wordRef("editor.speaker.err.notpng"), sizeWord: wordRef("editor.documents.err.size")}
	part := 0
	if k > 0 {
		part = 1 + (k-1)/mod.DocumentLookStates
	} else {
		r.backing = backingBlack
	}
	size := ui.DocumentPanelRects()[part].Size()
	r.w, r.h = size.X, size.Y
	return r
}

// checkRegisterLook refuses the first picture of r's look that its rule does
// not take, at the picture's line.
func checkRegisterLook(r mod.DocumentRegister) error {
	for k, p := range r.Look {
		if p.File == "" {
			continue
		}
		if err := documentLookRule(k).takes(p.Bytes); err != nil {
			return itemFileError(r.Mod, r.File, p.Line, "%s %q: %v", mod.DocumentLookKeys[k], p.File, err)
		}
	}
	return nil
}

// lookArt is stock with the look of register r over it. The panel draws
// opaque bitmaps, so a button is laid over its piece of the register's sheet
// here. A control without pictures of its own keeps the game's.
func lookArt(stock *ui.DocumentPanelArt, r mod.DocumentRegister) *ui.DocumentPanelArt {
	art := *stock
	if c, err := mod.ParseTerrainColour(r.TextColor); err == nil {
		art.Ink = c
	}
	if img, err := modPictureRGBA(r.Look[0].Bytes, documentLookRule(0)); err == nil {
		art.Sheet = img
	}
	rects := ui.DocumentPanelRects()
	for part, frames := range [][]**image.RGBA{
		{&art.Left[0], &art.Left[1], &art.Left[2]},
		{&art.Right[0], &art.Right[1], &art.Right[2]},
		{&art.OK[0], &art.OK[2], &art.OK[3]},
	} {
		var last *image.RGBA
		for state, frame := range frames {
			k := 1 + part*mod.DocumentLookStates + state
			if img, err := decodeModPicture(r.Look[k].Bytes, documentLookRule(k)); err == nil {
				at := rects[1+part]
				last = image.NewRGBA(image.Rectangle{Max: at.Size()})
				draw.Draw(last, last.Bounds(), art.Sheet, at.Min, draw.Src)
				draw.Draw(last, last.Bounds(), img, img.Bounds().Min, draw.Over)
			}
			if last != nil {
				*frame = last
			}
		}
	}
	return &art
}

// RegisterClosed queues the close of a mod register's panel for the next
// tick: one close of the register, then each entry the player reached.
func (s documentSource) RegisterClosed(register int32, seen []int32) {
	folder, _, ok := s.liveRegister(register)
	if !ok {
		return
	}
	mw := s.f.live
	mw.pending = append(mw.pending, sim.DocumentRead(register, 0))
	owner, source, ok := folder.SourceRegister()
	if !ok || source == 0 || owner != folder.Mod {
		return
	}
	for _, e := range seen {
		if e != 0 {
			mw.pending = append(mw.pending, sim.DocumentRead(source, e))
		}
	}
}

// documentArt is the front end's one copy of the panel's bitmaps, loaded on
// first use and cached the way tipArt already is.
func (f *FrontEnd) documentArt() *ui.DocumentPanelArt {
	if f == nil {
		return nil
	}
	if f.docArtCache.Tried() {
		return f.docArtCache.Value()
	}
	f.docArtCache.begin()
	if f.Archives == nil {
		return nil
	}
	a, err := LoadDocumentPanelArt(f.Archives.artSource(), ScreensDescription(f.profile()))
	if err != nil {
		return nil
	}
	a.SpreadFullFirstLine = f.files().spreadFullFirstLine
	a.ArrowLightsByPage = f.files().arrowLightsByPage
	return f.docArtCache.store(a)
}

// documentFont is the front end's one copy of font4, loaded on first use.
//
// IT CARRIES THE INSTALL'S OWN LANGUAGE SELECTOR, set here for the reason
// frontend.go sets it on font1: the document text is the install's bytes, CP866
// on a Russian root, and a font without the selector draws those bytes as the
// wrong glyphs. Reading the selector cannot fail — an install that names no
// language selects 0, the identity rule.
func (f *FrontEnd) documentFont() *text.Font {
	if f == nil {
		return nil
	}
	return f.Presentation.documentFont(&f.InstallResources)
}

func (p *Presentation) documentFont(in *InstallResources) *text.Font {
	if p.docFontCache.Tried() {
		return p.docFontCache.Value()
	}
	p.docFontCache.begin()
	if in.Archives == nil {
		return nil
	}
	// Share the generator's name font: same font, same selector.
	if name := in.pickFont(nameFontPick, nil); name != nil {
		return p.docFontCache.store(name)
	}
	font, err := LoadFont(in.Archives.Containers, DocumentFont, FontCoverage)
	if err != nil {
		return nil
	}
	font.Selector = LanguageSelector(in.Archives.Containers)
	return p.docFontCache.store(font)
}
