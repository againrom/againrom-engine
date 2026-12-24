package game

import (
	"errors"
	"fmt"
	"image"

	"againrom/pkg/render/terrain"
	"againrom/pkg/screenart"
	"againrom/pkg/town"
)

// roomView is the page adapter for every room and square.
func (t *townScreen) roomView(room string) roomPageView {
	return roomPageView{t: t, d: t.townDescription(), room: room}
}

func (v roomPageView) scene() *town.Scene {
	if v.d == nil {
		return nil
	}
	return v.t.viewScene(v.d, v.room)
}

// TownClickSounds: the first game's tavern and school buttons request their
// rooms' own sounds alone (TOWN-548). The second game's inn stands in the
// square, not here: its Exit asks for Out at the press, Get and About for
// nothing there (R2-ENGINE-3930).
func (t *townScreen) TownClickSounds() bool { return t.hostRules().ClickSounds }

// roomEvent is an event a town host or a room page raises on a room: the
// press of a roster cell or of the leave button, the offers of a roster and a
// lesson taught. The room description's sound table binds an event to the
// requests a room makes; a room whose table names none stays silent.
type roomEvent string

const (
	roomEventCellPress roomEvent = "cell-press"
	roomEventLeave     roomEvent = "leave-press"
	roomEventTalk      roomEvent = "talk"
	roomEventDismiss   roomEvent = "dismiss"
	roomEventHire      roomEvent = "hire"
	roomEventHireShort roomEvent = "hire-short"
	roomEventTeach     roomEvent = "teach"
)

// raiseRoomEvent raises ev on the page of room.
func (t *townScreen) raiseRoomEvent(room townRoom, ev roomEvent) {
	t.roomSound(townRoomName(room), string(ev))
}

// raiseShownRoomEvent raises ev on the shown room of a composed town, the
// second game's inn.
func (t *townScreen) raiseShownRoomEvent(ev roomEvent) {
	t.shownRoomSound(string(ev))
}

// shopRoomSound is the first game's shop page binding of the shop's own
// events, the data form of a room sound request.
func (t *townScreen) shopRoomSound(on string) { t.roomSound("shop", on) }

// roomSound requests what the room description's sound table binds to one
// named room event. Every town room interface sound goes through it.
func (t *townScreen) roomSound(room, on string) {
	if t == nil || t.sess == nil || t.townDescription() == nil {
		return
	}
	t.roomView(room).scene().Trigger(on)
}

// shownRoomSound requests a room event on the shown room of a composed
// town, the second game's shop and inn, whose names the description gives.
func (t *townScreen) shownRoomSound(on string) {
	if _, room, ok := t.composedRoom(); ok {
		t.roomSound(room, on)
	}
}

func (t *townScreen) shopPage() *town.Scene { return t.roomView("shop").scene() }

// loadRoomSceneArt resolves a room scene's art as room description d names
// it: its pictures by entry name, and the problems of the entries that did
// not load joined into one error. A required entry that fails answers no
// pictures, and so does a nil description.
func loadRoomSceneArt(d *town.Description, room string, src terrain.EntrySource) (map[string][]image.Image, error) {
	if d == nil {
		return nil, nil
	}
	for i := range d.Rooms {
		r := &d.Rooms[i]
		if r.Name != room || r.Scene == nil {
			continue
		}
		art, err := town.LoadArt(r.Scene, screenArtOf(src))
		if err != nil {
			return nil, err
		}
		var problems []error
		for _, p := range art.Problems {
			problems = append(problems, errors.New(p))
		}
		return art.Frames, errors.Join(problems...)
	}
	return nil, nil
}

// roomPageArt resolves a room page's own art, outside its scene, as room
// description d names it. A nil description, or a room it does not name, is
// an error.
func roomPageArt(d *town.Description, room string, src terrain.EntrySource) (*screenart.Set, error) {
	if d != nil {
		for i := range d.Rooms {
			if r := &d.Rooms[i]; r.Name == room {
				return screenArtOf(src).Load(room, r.Art)
			}
		}
	}
	return nil, fmt.Errorf("room %s: no page art", room)
}

// roomEvents are the events the ROM1 campaign raises on its room pages: a
// shop rack picked by the player, the merchant's reactions to a trade, a
// school lesson and a change of the shown member's class.
var roomEvents = []string{"rack", "merchant-yes", "merchant-no", "train", "class-change"}

func (t *townScreen) inTavernInterior() bool {
	return t != nil && (t.room == roomTavern || t.room == roomTalk && t.dialogueBuilding == TownTavern)
}

// leaveTavernInterior pauses the tavern page and releases the tavern's room
// audio once the screen is elsewhere.
func (t *townScreen) leaveTavernInterior() {
	if t == nil {
		return
	}
	t.roomView("tavern").scene().SetActive(false, t.inTavernInterior())
	if !t.inTavernInterior() {
		t.commitHires()
		if t.composed != nil {
			t.composed.seatFrames = nil
		}
		if t.audioRoom == "tavern" {
			t.destroyRoomAudio()
		}
	}
}

// commitHires puts the squads in the original's order once the party has left
// the inn: it sends all hired types in one command, which makes a Group and the
// men of each type in type order, after everyone else (MERC-HIRE-003,
// PARTY-040).
func (t *townScreen) commitHires() {
	if !t.hiresPending || t.sess == nil || t.sess.Town == nil {
		return
	}
	t.hiresPending = false
	t.sess.Town.orderHires(t.sess.Carried)
	t.sess.Town.giveRuntimeIDs(t.sess.Carried, true)
	t.clampTownMember()
	t.composeShopFaces()
}

// TavernInteriorActive pauses the inn's pictures while the room is not the
// focused live screen; its clocks keep the time (TAVERN-103).
func (t *townScreen) TavernInteriorActive(active bool) {
	if t == nil || t.sess == nil || t.townDescription() == nil || t.townDescription().Room("tavern") == nil {
		return
	}
	t.runScene(t.roomView("tavern").scene(), active, t.inTavernInterior())
}

func (t *townScreen) inShopInterior() bool { return t != nil && t.AtTownShop() }

// ShopInteriorActive freezes the shop page's clocks while the shop is not the
// focused live room. Its clocks keep the time over a pause and a visit
// elsewhere (SHOP-ANIMATION-084).
func (t *townScreen) ShopInteriorActive(active bool) {
	if t != nil && t.hostRules().Pages == town.PagesEntry {
		if t.composed != nil && t.AtTownShop() {
			t.roomActive(active)
		}
		return
	}
	if t == nil || t.sess == nil {
		return
	}
	t.runScene(t.shopPage(), active, t.inShopInterior())
}

// AdvanceShopInteriorAnimation is one paint of the shop page.
func (t *townScreen) AdvanceShopInteriorAnimation() {
	if t == nil || !t.inShopInterior() {
		return
	}
	t.advanceShopSecondTip()
	if t.hostRules().Pages == town.PagesEntry {
		if t.composed != nil {
			t.advanceRoom()
		}
		return
	}
	t.shopPage().Advance()
}
