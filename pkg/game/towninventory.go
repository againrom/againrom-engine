package game

import (
	"fmt"
	"image"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type townPackState struct {
	packBase int
	// packPlaces is each member's own place in the strip by his ID; the other
	// member's row shows where he left it (SHOP-PICKER-043, R2-ENGINE-6080).
	packPlaces map[string]int
}

func (s townPackState) packPlace(m *mapload.PartyMember) int {
	if m == nil {
		return 0
	}
	return s.packPlaces[m.ID]
}

func (s *townPackState) scrollPack(places, stacks int, m *mapload.PartyMember) {
	s.packBase = min(max(s.packBase+places, 0), ui.TownPackMax(stacks))
	if m == nil || m.ID == "" {
		return
	}
	if s.packPlaces == nil {
		s.packPlaces = map[string]int{}
	}
	s.packPlaces[m.ID] = s.packBase
}

// The purse scrolls with the stacks. It occupies position zero or n.
func (s townPackState) packStackOf(i, n int, moneyLast bool) int {
	k := s.packBase + i
	if !moneyLast {
		return k - 1
	}
	if k == n {
		return -1
	}
	return k
}

func (s townPackState) packView(stacks []sim.ItemStack, balance int64, moneyLast, signed bool, cell func(sim.ItemStack) ui.ShopCell) ui.TownPack {
	end := ui.TownPackMax(len(stacks))
	s.packBase = min(s.packBase, end)
	v := ui.TownPack{PackOffset: s.packBase, PackBack: s.packBase > 0, PackForward: s.packBase < end}
	for i := range v.Pack {
		k := s.packStackOf(i, len(stacks), moneyLast)
		switch {
		case k == -1:
			v.Pack[i] = ui.ShopCell{Money: true, MoneySigned: signed, Count: sim.PurseWord(balance), Balance: balance}
		case k >= 0 && k < len(stacks):
			v.Pack[i] = cell(stacks[k])
		}
	}
	return v
}

func (in *InstallResources) townPackCell(st sim.ItemStack, icon *image.RGBA, usable bool, info []string) ui.ShopCell {
	return ui.ShopCell{
		Icon: icon, Count: st.Count, Back: shopCellBack(usable, false), Mine: true, Unpriced: true,
		Star: tableFiles(in.Table).itemShowsStarTrail(st.Instance(), int64(st.Count)), Info: info,
	}
}

type townBookState struct {
	shopBook bool
	// shopBookPage is the open book's page; opening the book shows page 0.
	shopBookPage int
}

type townBookSource struct {
	in     *InstallResources
	member *mapload.PartyMember
	icon   func(uint16) *image.RGBA
}

// bookCaster is a member in a town as the rules of his book read him.
func bookCaster(m *mapload.PartyMember, table *mapload.Table) sim.Entity {
	d, _, _ := mapload.PartySpawnWithTable(*m, table)
	return sim.Entity{KnownSpells: m.KnownSpells, Book: m.Book, Mind: d.Mind, Spirit: d.Spirit,
		Skill: d.Skill, SkillXP: d.SkillXP}
}

func (b townBookSource) entries() ([]ui.SpellEntry, bool) {
	member := b.member
	if member == nil {
		return nil, false
	}
	e := bookCaster(member, b.in.Table)
	names := spellNamesFrom(b.in.Table, b.in.Words.SpellBookNames)
	ground := spellBookRows(b.in.Table)
	rows := spellBookOrder(b.in.Table, ground)
	spells, catalog := selectedSpellbook(mapload.SpellGameOf(b.in.Table), mapload.TableRules(b.in.Table), []sim.Entity{e}, mapload.SpellRules(b.in.Table), names, b.in.Words, b.icon, rows)
	if catalog {
		markMovedSpells(spells, rows, ground, modSpellIcons(b.in.Table))
		return spells, true
	}
	return spellbookOf(mapload.SpellGameOf(b.in.Table), mapload.TableRules(b.in.Table), e, mapload.SpellRules(b.in.Table), names, b.in.Words, b.icon, ground), false
}

func (s townBookState) bookView(source func() townBookSource) ui.TownBook {
	if !s.shopBook {
		return ui.TownBook{}
	}
	spells, catalog := source().entries()
	return ui.TownBook{Book: true, BookPage: s.shopBookPage, Spells: spells, SpellCatalog: catalog}
}

func (s *townBookState) pressBook(source func() townBookSource, toggle bool) ui.TownAction {
	page := s.shopBookPage + 1
	if toggle {
		s.shopBook = !s.shopBook
		page = 0
	}
	if !s.shopBook {
		return ui.TownAction{}
	}
	b := source()
	spells, _ := b.entries()
	pages := ui.TownBookPages(len(spells))
	s.shopBookPage = page % pages
	if pages < 2 {
		return ui.TownAction{}
	}
	return ui.TownAction{Msg: fmt.Sprintf(b.in.Words.Engine.Text("town.book.page"), s.shopBookPage+1, pages)}
}
