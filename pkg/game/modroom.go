package game

import (
	"image"
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/modui"
	"againrom/pkg/sim"
	"againrom/pkg/town"
	"againrom/pkg/ui"
)

func (t *townScreen) ModTownKey() (int, string) {
	e, _ := t.townBook().entries().Town(t.campaignTown().townID())
	return e.ID, e.Key
}

func (t *townScreen) NewModRoom(hero string) ui.ModRoom {
	return &modRoom{host: t, hero: hero, index: t.shopMember}
}

type modRoom struct {
	host                   *townScreen
	subject                ui.InventorySubject
	hero, member           string
	index, position, count int
	stats                  bool
	townPackState
	townBookState
}

func (r *modRoom) Pick(step int) bool {
	party := r.host.sess.Carried
	roster := slices.DeleteFunc(townPickerMembers(party), func(i int) bool {
		return r.hero == "mage" && !party[i].Mage || r.hero == "fighter" && party[i].Mage
	})
	if len(roster) == 0 {
		return false
	}
	at := slices.Index(roster, r.index)
	if r.count != 0 && (at < 0 || party[r.index].ID != r.member) {
		return false
	}
	n := len(roster)
	at = (max(0, at) + step%n + n) % n
	r.position, r.count = at, n
	i := roster[at]
	if r.index != i {
		r.packBase = r.packPlace(&party[i])
		r.shopBookPage = 0
	}
	r.index, r.member = i, party[i].ID
	return true
}

func (r *modRoom) Snapshot() modui.Snapshot {
	snap, face := r.host.memberSnapshot(r.index)
	r.subject = face
	return snap
}

func (r *modRoom) source() townBookSource {
	t := r.host
	return townBookSource{in: t.in, member: &t.sess.Carried[r.index], icon: t.shopSpellIcon}
}

func (r *modRoom) Book(toggle bool) string { return r.pressBook(r.source, toggle).Msg }
func (r *modRoom) Mode()                   { r.stats = !r.stats }

func (r *modRoom) stacks() []sim.ItemStack {
	shop := r.host.shopController
	shop.shopMember = r.index
	return r.host.modStacks(&shop, shop.sess.Carried[r.index])
}

func (r *modRoom) Scroll(step int) {
	r.scrollPack(step, len(r.stacks()), &r.host.sess.Carried[r.index])
}

func (r *modRoom) Frame(page modui.Row, buttons []ui.TownSurfaceButton, pack bool) (ui.TownRoomView, *ui.TownPackView) {
	t := *r.host
	t.shopMember, t.townStats, t.shopBook = r.index, r.stats, r.shopBook && page.Book
	v := ui.TownRoomView{Pane: true, Font: t.in.Font.Value(), Buttons: buttons, ButtonStyle: t.in.roomButtonStyle(t.townDescription()), TavernArt: &ui.TownTavernArt{}}
	var pane town.PaneSpec
	if spec := t.chapterPane("shop"); spec != nil {
		pane = *spec
	}
	pane.Book = page.Book
	t.shop.face = func(int) (*image.RGBA, *ui.SlotMask, [sim.EquipSlots][]string) {
		return r.subject.Figure, r.subject.SlotMask, r.subject.SlotInfo
	}
	v.Hero, v.HeroSlotMask, v.HeroSlotInfo = t.heroPane(&pane)
	v.Hero.Member, v.Hero.MemberCount = r.position, r.count
	var art *ui.ShopScreenArt
	if t.art != nil {
		art = t.shopArt()
	}
	if art != nil {
		if art.Menu != nil {
			v.TavernArt.CommandUpper = art.Menu
		}
		for i, pic := range art.Button {
			if pic != nil {
				v.TavernArt.CommandButtons[i] = pic
			}
		}
	}
	v.Page = buildRoomPage(nil, nil, 0, 0, roomPageContents{surface: &v, mod: &page})
	layout := ui.FirstShopLayout()
	if t.shopBook {
		b := &ui.TownBookView{TownBook: r.bookView(r.source), Bar: layout.Table.Add(pane.BookOffset.Pt()), Hit: layout.Table, Font: v.Font}
		if art != nil {
			b.Art = art.Book
		}
		v.BookView = b
	}
	if !pack {
		return v, nil
	}
	var rules town.ShopSpec
	if d := t.townDescription(); d != nil {
		if shop := d.Room("shop"); shop != nil && shop.Shop != nil {
			rules = *shop.Shop
		}
	}
	p := r.packView(r.stacks(), int64(t.sess.Town.Gold()), rules.MoneyLast, rules.MoneySigned, func(st sim.ItemStack) ui.ShopCell {
		item := st.Instance()
		return t.in.townPackCell(st, t.shopItemIcon(item), t.shopUsable(mapload.CodeOf(item)), t.itemInfo(item))
	})
	for i, c := range p.Pack {
		if c.Money {
			p.Pack[i].Info = purseInfo(nil, t.in.Words, c.Balance)
		}
	}
	return v, &ui.TownPackView{TownPack: &p, Layout: layout.TownPackLayout, Art: art, Font: v.Font, PriceFont: v.Font}
}

func (t *townScreen) modPlateArt(art *ui.ShopScreenArt, d *town.Description) ui.ModPlateArt {
	if art == nil || t.in == nil {
		return ui.ModPlateArt{}
	}
	return ui.ModPlateArt{Menu: art.Menu, Style: t.in.roomButtonStyle(d)}
}

func (t *townScreen) ModPlate() ui.ModPlateArt {
	if t.art == nil || t.in == nil {
		return ui.ModPlateArt{}
	}
	return t.modPlateArt(t.shopArt(), t.townDescription())
}

func (t *townScreen) ModSquares(visit func(ui.ModSquare)) {
	b := t.townBook()
	if t.in != nil && t.in.Archives != nil {
		if catalog := t.in.Campaign.Value().Towns; catalog != nil {
			b = catalog
		}
	}
	if b.entries() == nil {
		return
	}
	for _, e := range b.entries().Towns {
		d := b.description(e.ID, e.Hooks)
		square := ui.ModSquare{ID: e.ID, Key: e.Key}
		if d != nil && t.in != nil && t.in.Archives != nil {
			l := b.modTownArtOf(d, t.in.Archives)
			if l == nil {
				l = t.in.Archives.townArtOf(d)
			}
			square.Occupied = func(rect image.Rectangle) bool {
				return d.Mask.Occupied(onFirstRead(l.square).Value(), rect, d.Hotspots)
			}
			square.Plate = func() ui.ModPlateArt { return t.modPlateArt(onFirstRead(l.shop).Value(), d) }
		}
		visit(square)
	}
}
