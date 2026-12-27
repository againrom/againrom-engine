package game

import (
	"image"
	"slices"
	"sync"

	"againrom/pkg/data"
	"againrom/pkg/screenart"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

// mapInnKey keeps the page's scene and art apart from every town's.
const mapInnKey = "map-inn"

// mapInnTown is the first game's description of a session map's Inn page.
func mapInnTown() *town.Description { return firstMapInn() }

var firstMapInn = sync.OnceValue(func() *town.Description {
	return mapInnOf(shippedTown("rom1"), shippedTown("rom2-town1").Room("inn"))
})

// mapInnOf is town d with one more room, the map Inn's: the places, layers and
// controls of shape over the pictures, pane and music of d's own tavern. Every
// picture is optional, so an install without one loses that picture alone.
// Nothing d or shape holds is changed.
func mapInnOf(d *town.Description, shape *town.RoomSpec) *town.Description {
	tavern := d.Room("tavern")
	out, host, room, scene := *d, *d.Host, *shape, *shape.Scene
	host.Pages, host.Art, host.AudioRoom = town.PagesEntry, town.ArtManifest, town.AudioRoomRequested
	host.CurrentHookRoom, host.RequireArt = false, false
	own := slices.Concat(tavern.Art, tavern.Scene.Art)
	scene.Art, scene.Layers = innArtFrom(scene.Art, own), slices.Clone(scene.Layers)
	for i := range scene.Layers {
		if scene.Layers[i].Actor != "" {
			// The first game's candle and cauldron are keyed on black.
			scene.Layers[i].Mode = "over"
		}
	}
	room.Scene, room.Art = &scene, innArtFrom(room.Art, own)
	for _, a := range tavern.Art {
		if slices.Contains(tavernHeroSheets[:], a.Name) {
			a.Required = false
			room.Art = append(room.Art, a)
		}
	}
	room.Pane, room.MusicRule = tavern.Pane, tavern.MusicRule
	room.Enter = []town.Step{{Composer: "reset"}, {Hook: "set-room"}, {Hook: "tip"}, {Hook: "faces"}}
	room.Exit = nil
	out.Town, out.Host = mapInnKey, &host
	out.Rooms = []town.RoomSpec{*d.Room("shop"), room}
	return &out
}

// innArtFrom is each entry of shape as own reads the same archive path; an
// entry own has no picture for is left out.
func innArtFrom(shape, own []town.ArtSpec) []town.ArtSpec {
	var out []town.ArtSpec
	for _, a := range shape {
		if i := slices.IndexFunc(own, func(o town.ArtSpec) bool { return o.Key == a.Key }); i >= 0 {
			e := own[i]
			e.Name, e.Required = a.Name, false
			out = append(out, e)
		}
	}
	return out
}

// parcelKey is the parcel quest's key; its subject is the item's code.
const parcelKey = "quest5"

// questSeatPicture is what card o shows in its seat on a page with no pictures
// of the quest kinds: its target's portrait, the parcel's icon, else the
// visitor's own figure (DIV-7241). It is made once per card and visit.
func (t *townScreen) questSeatPicture(page *screenart.Set, seats *town.SeatSpec, o sim.InnOption) []image.Image {
	v, mark := t.visit, questMarkOf(o)
	if made, ok := v.seatPictures[mark]; ok {
		return made
	}
	var pic image.Image
	if p := t.questPortrait(v.live.world, o); p != nil {
		pic = p
	} else if o.Key == parcelKey {
		if icon := t.rewardIcon(data.ItemCode(uint16(o.Subject))); icon != nil {
			pic = icon
		}
	}
	if pic == nil {
		mage := 0
		if k := t.shopMember; k >= 0 && k < len(t.sess.Carried) && t.sess.Carried[k].Mage {
			mage = 1
		}
		pic = page.Picture(tavernHeroSheets[mage])
	}
	var made []image.Image
	if pic != nil && !pic.Bounds().Empty() {
		made = []image.Image{fittedPicture(pic, seatBox(seats))}
	}
	if v.seatPictures == nil {
		v.seatPictures = map[questMark][]image.Image{}
	}
	v.seatPictures[mark] = made
	return made
}

// fittedPicture is pic centred in a box of size, made smaller to fit when it
// is larger.
func fittedPicture(pic image.Image, size image.Point) *image.RGBA {
	out, from := image.NewRGBA(image.Rectangle{Max: size}), pic.Bounds()
	w, h := from.Dx(), from.Dy()
	switch {
	case w <= size.X && h <= size.Y:
	case w*size.Y > h*size.X:
		w, h = size.X, max(h*size.X/w, 1)
	default:
		w, h = max(w*size.Y/h, 1), size.Y
	}
	at := size.Sub(image.Pt(w, h)).Div(2)
	for y := range h {
		for x := range w {
			out.Set(at.X+x, at.Y+y, pic.At(from.Min.X+x*from.Dx()/w, from.Min.Y+y*from.Dy()/h))
		}
	}
	return out
}

// innRowWords are the engine's words for the main text rows of the Inn page
// that the first game's shorter main.txt does not hold.
var innRowWords = map[int]string{
	285: "inn.kill", 286: "inn.hunt", 287: "inn.group", 288: "inn.escort", 289: "inn.parcel", 290: "inn.message",
	292: "inn.zombies", 293: "inn.skeletons", 294: "inn.ghosts", 295: "inn.intercept", 296: "inn.raid", 297: "inn.rival",
	317: "inn.at.11", 318: "inn.at.12", 319: "inn.at.13", 320: "inn.at.14", 321: "inn.at.15",
	322: "inn.at.21", 323: "inn.at.22", 324: "inn.at.23", 325: "inn.at.24", 326: "inn.at.25",
	327: "inn.at.31", 328: "inn.at.32", 329: "inn.at.33", 330: "inn.at.34", 331: "inn.at.35",
	332: "inn.at.41", 333: "inn.at.42", 334: "inn.at.43", 335: "inn.at.44", 336: "inn.at.45",
	337: "inn.at.51", 338: "inn.at.52", 339: "inn.at.53", 340: "inn.at.54", 341: "inn.at.55",
	342: "inn.quests", 343: "inn.none", 344: "inn.given", 345: "inn.goal", 346: "inn.goal.of",
	351: "inn.get", 352: "inn.about", 353: "inn.upgrade", 354: "inn.magic", 355: "inn.selected",
	356: "inn.get.award", 357: "inn.about.award", mainSlotRewardAlly: "inn.ally",
}

// fillInnWords gives the Inn page's rows the engine's words where the
// install's text has no line for them. An install with no main text at all
// keeps the authored set.
func (w *InstallWords) fillInnWords(out *ui.Words) {
	if w == nil || w.main.Lines() == 0 {
		return
	}
	encode := func(s string) string { return EncodeInstallText(s, w.Selector) }
	book := out.Engine
	for slot, id := range innRowWords {
		if out.Hover[slot] == "" {
			out.Hover[slot] = encode(book.Text(id))
		}
	}
	if _, ok := w.Global(mainSlotQuestNone); !ok {
		out.QuestNone = encode(book.Text("inn.none"))
	}
	out.QuestReward = encode(book.Text("inn.reward"))
	for _, l := range []struct {
		row  int
		word *string
		text string
	}{
		{patchSlotQuestAccepted, &out.QuestAccepted, book.Text("inn.accepted")},
		{patchSlotQuestDone, &out.QuestDone, book.Text("inn.done")},
		{patchSlotQuestReturn, &out.QuestReturn, book.Text("inn.return")},
		{patchSlotQuestFailed, &out.QuestFailed, book.Text("inn.failed")},
		{patchSlotQuestLost, &out.QuestLost, book.Text("inn.lost")},
		{patchSlotQuestCancel, &out.QuestCancel, book.Text("inn.cancel")},
	} {
		if _, ok := w.patchRow(l.row); !ok {
			*l.word = encode(l.text)
		}
	}
}
