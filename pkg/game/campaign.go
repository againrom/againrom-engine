package game

import (
	"maps"
	"slices"
	"sort"

	"againrom/pkg/campaignset"
	"againrom/pkg/data"
	"againrom/pkg/formats/reg"
	"againrom/pkg/herokind"
	"againrom/pkg/mod"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
	"againrom/pkg/vfs"
)

// ScenarioRegistry is the ADDRESS the campaign's own spine is loaded from,
// composed exactly as NPCRegistry beside it is (mission.go): the campaign
// container's identity segment and the entry inside it, so a renamed container
// moves the maps, the NPC table and this together.
var ScenarioRegistry = campaignset.Registry

// The three keys a town building's offer list is written under, and the one
// registry section every mission record is a child of. Each key name is the
// registry's own, spelled once here; nothing else in this package spells them.
const (
	innMissionKey  = campaignset.InnKey
	shopMissionKey = campaignset.ShopKey
	tcMissionKey   = campaignset.TCKey

	// autoGetMissionKey is the key a [Mission<n>] section declares its own
	// successor under. It is spelled once here, same as the three offer keys
	// above.
	autoGetMissionKey = "AutoGetMission"

	generalSection    = "General"
	totalMissionsKey  = "TotalMissions"
	mainMissionStride = campaignset.Stride

	// The four keys a chapter carries beside its three offer lists, each
	// spelled once here like the four above it.
	//
	// innNPCKey IS THE INN'S OTHER HALF and it is read for the first time in
	// this story. REG-SCN-064 closed REG-SCN-059's unpaired InnNPC:
	// InnNPC[i] pairs POSITIONALLY with InnMission[i], so a tavern that
	// listed missions without the NPCs holding them would be listing half a
	// mechanism.
	innNPCKey          = "InnNPC"
	shopMinKey         = "ShopMinPrice"
	shopMaxKey         = "ShopMaxPrice"
	mapObjectKey       = "MapObject"
	paymentKey         = "Payment"
	addHeroKey         = "AddHero"
	mercenaryCountKey  = "MercenaryCount"
	mercenariesKey     = "Mercenaries"
	enableMercenaryKey = "EnableMercenary"

	// The two keys a chapter grants campaign documents under (REG-SCN-097).
	//
	// THE SECOND ONE IS SPELLED AS THE FILE STORES IT AND NOT AS IT READS.
	// A .reg node's name field is sixteen bytes and the format cuts a longer
	// name at fifteen, recording the cut in the node's own kind word
	// (pkg/formats/reg's flagTruncated). `AddTextDocument` is exactly fifteen
	// characters and survives; `AddPictureDocument` does not, and every
	// shipped scenario stores it as `AddPictureDocum`. A reader spelling the
	// untruncated name finds no key at all, on either root, and the picture
	// element mission 60 grants would silently never arrive.
	addTextDocumentKey    = "AddTextDocument"
	addPictureDocumentKey = "AddPictureDocum"
)

// Campaign is the mission set `scenario.reg` declares, and the ONE thing
// this tree reads out of it: which missions exist, which of them are main
// missions, which of them a town building hands out, and — per section —
// the successor it declares under AutoGetMission.
//
// IT IS NOT A TOWN AND IT DOES NOT PRETEND TO BE. The campaign's real spine is
// three town buildings — a tavern, a shop and a school — each holding an offer
// list the player consumes by visiting it (REG-SCN-064). That is a subsystem
// and this tree does not have it. What this type reads is the DATA those
// buildings are driven from, which is enough to say which missions exist and
// where the town's part of the campaign begins, and not enough to say which
// mission a player would be offered next inside it.
//
// EVERY NUMBER HERE COMES OUT OF THE FILE. There is no mission number, no
// count and no stride written as a value in this package: the sections are
// enumerated, the offer keys are read, and what is main and what is offered
// falls out of both. A modded scenario answers for its own contents, which is
// the standing rule against hardcoding applied to the one place a literal
// ladder would have been easiest.
type Campaign struct {
	// movedSides are the sides 1 to 9 a later chapter of the registry listed.
	movedSides []movedSide
	sideTown   int
	// Last retains each installed LastMission flag, including side sections.
	Last map[int]bool
	// Declared is [General] TotalMissions as the file states it, or zero
	// where the key is absent. It is READ AND REPORTED AND NEVER USED AS A
	// BOUND — the sections are what exist, and a count that disagreed with
	// them would be a fact about the file worth seeing rather than a reason
	// to drop a section. Whether the original reads this key at all is
	// itself open (REG-SCN-059's own Unknown).
	Declared int

	// MercenaryCount is the fifteen-entry initial tavern pool from [General].
	// The index is the zero-based form of the game's one-based mercenary type.
	MercenaryCount []int

	// Main is every [Mission<n>] section whose number is a whole multiple of
	// ten, ascending: the campaign's main missions, which REG-SCN-059
	// establishes are numbered by tens. A stock scenario holds fifteen.
	Main []int

	// Side is every other [Mission<n>] section, ascending — nine on a stock
	// scenario, and each of them a mission a building offers beside a main
	// one rather than a step of the campaign.
	Side []int

	// Offered is every mission named by any of the three building keys, over
	// every section, ascending and distinct, with the zero sentinel dropped
	// — InnMission's own "this NPC has nothing to give" (REG-SCN-064).
	//
	// IT IS THE SET THE TOWN HANDS OUT, and its LOWER BOUND is the only
	// thing in this file that says where the town's part of the campaign
	// begins. On a stock scenario it holds twenty-six missions and starts at
	// thirty: missions 10 and 20 are named by no building at all.
	Offered []int

	// Auto is the successor each [Mission<n>] section declares under its own
	// AutoGetMission key, keyed by the mission that declares it.
	//
	// AutoAdvance is how this is read.
	Auto map[int]int
	// Links are the mods' AutoGetMission lists, keyed by the mission whose
	// row states one; forHero reads them into Auto for one starting hero.
	Links        map[int][]mod.AutoLink
	TownAfter    map[int]bool
	TownBoundary int
	missionTowns map[int][]int
	// BankMissions is the last mission whose win a scenario bank keeps, for
	// a campaign whose wins open places on the world map; 0 for a campaign
	// its registry leads.
	BankMissions int

	// MapObjects is each mission record's campaign-map object. It is kept
	// apart from Chapters because a section may carry only this record field
	// and still have no town data.
	MapObjects map[int]int

	// Chapters is every [Mission<n>] section's own building data, keyed by the
	// mission that declares it.
	//
	// IT DOES NOT REPLACE Offered AND Offered IS NOT DERIVED FROM IT. Offered
	// is the merged, deduplicated SET a town hands out, and it is what
	// NextMission, TownBegins and Offer.Town all read; this map keeps the
	// three lists APART, per section, because a town has three buildings and
	// each one hands out its own. Both are read from the same loop over the
	// same sections and neither is computed from the other, so the answer
	// NextMission gave before this story is the answer it gives after it —
	// see this file's own doc above: "IT IS NOT A TOWN AND IT DOES NOT
	// PRETEND TO BE" is now false of the DATA and still true of this type,
	// which reads and does not decide.
	//
	// A section carrying none of the six keys gets no entry, so the map holds
	// the town chapters and not every mission.
	Chapters map[int]Chapter

	// TransitionRewards is an authored reward paid when a completed mission
	// crosses a campaign transition. It is deliberately separate from
	// Chapter.Payment: the latter is shipped scenario.reg data, while this map
	// is a configurable product rule and must never make an absent Payment key
	// look present.
	TransitionRewards map[int]int

	// Shown is the number the player's text names a mission by where it
	// differs from the mission's number: the editor's test play mission shows
	// the number of the map it plays. It never keys routing or a save.
	Shown map[int]int

	// Towns is the town catalog the campaign's party travels between, as the
	// install's edition names it; nil holds town 1 alone.
	Towns *townBook

	// EndStage is the edition's bank stage that ends the campaign; 0 where
	// the registry's LastMission does.
	EndStage int32

	// worldMap is the world-map catalog LoadCampaign read beside the
	// scenario; the world-map assets take it. Nil for a campaign read
	// from a registry alone.
	worldMap *worldMapCatalog
}

// firstTownTransitionReward is the owner's authored reward for completing the
// prologue and entering the town. It is not an original-game fact and is not
// read from scenario.reg.
const firstTownTransitionReward = 500

// WithDefaultTransitionRewards installs the product's default authored reward
// policy. The transition mission is derived from the campaign: it is the last
// main mission before the first mission any town building offers. Callers may
// replace TransitionRewards afterwards; Town reads the map and holds no second
// copy of the policy.
func WithDefaultTransitionRewards(c Campaign) Campaign {
	firstTown, ok := c.TownBegins()
	if !ok {
		return c
	}
	transition := 0
	for _, n := range c.Main {
		if n >= firstTown {
			break
		}
		transition = n
	}
	if transition == 0 {
		return c
	}
	c.TransitionRewards = map[int]int{transition: firstTownTransitionReward}
	return c
}

// Reward is the total gold a completion pays: the scenario's own Payment and
// the separately disclosed authored transition reward.
func (c Campaign) Reward(n int) int {
	return c.Chapters[n].Payment + c.TransitionRewards[n]
}

// Chapter is one [Mission<n>] section's town data: the three offer lists
// REG-SCN-064 establishes, the NPC list the inn's own pairs with, the shop's
// two price bounds and the mission's declared payment.
//
// THE ARRAYS ARE THE FILE'S OWN ORDER AND NOTHING IS DROPPED FROM THEM — not
// the zero sentinel, not a duplicate, not a value another section already
// named. Offered drops all three because it is a set; this is a chapter, and
// InnMission[i] == 0 is a POSITION in it (the NPC at that index has nothing to
// give) rather than an absence. A reader that compacted the arrays would break
// the positional pairing REG-SCN-064 closed.
type Chapter struct {
	// Mission is the section this chapter was read from.
	Mission int

	// InnNPC and Inn are the tavern's two parallel arrays: the NPC at
	// InnNPC[i] holds the mission at Inn[i], and Inn[i] == 0 is the
	// sentinel for an NPC with nothing to give (REG-SCN-064).
	//
	// THEY MAY BE OF DIFFERENT LENGTHS HERE and are equal in 22/22 shipped
	// sections. Nothing pads or truncates them at the read: a modded
	// scenario's own file is what it is, and the pairing walks the shorter
	// of the two (plan R-1) at the one place that pairs them.
	InnNPC []int
	Inn    []int

	// Shop and School are the other two buildings' lists, read from
	// ShopMission and TCMission. `TC` is the school (REG-SCN-064).
	Shop   []int
	School []int

	// ShopMin and ShopMax are the chapter's own price bounds, and they are
	// carried for the one reason the shop screen needs them: a room that could
	// say nothing true about itself would be an empty rectangle. Nothing prices
	// anything with them.
	ShopMin int
	ShopMax int

	// Payment is what winning this mission pays (REG-SCN-067, Medium on the
	// reward reading). Zero is a section that declares none, which is 15 of
	// the shipped 24.
	Payment int
	AddHero []int

	// Mercenaries is the roster named by this chapter. EnableMercenary is the
	// permanent unlock reward applied when this section's mission is won.
	Mercenaries     []int
	EnableMercenary []int

	// TextDocuments and PictureDocuments are the campaign document values
	// this chapter grants, in the file's own order (REG-SCN-097). A value is
	// a NUMBER THAT FORMATS INTO A RESOURCE PATH and not an index into
	// anything here (MISSION-DOC-021).
	//
	// THEY ARE KEPT APART BECAUSE THE KIND IS THE KEY'S, not the value's:
	// the same value 1 is granted by both keys on a stock scenario —
	// mission 10 grants text 1 and mission 60 grants picture 1 — and they
	// resolve to two different files. Merging them into one list would
	// need a kind field per element anyway, which is what Document (town.go)
	// is; the split here keeps this type a transcription of the section and
	// leaves the pairing to the one place that appends.
	//
	// Nothing is dropped: a zero, a duplicate and a value another section
	// already named are all kept, on Chapter's own rule above.
	TextDocuments    []int
	PictureDocuments []int
}

// AutoAdvance is the successor mission n's own [Mission<n>] section declares
// — read off Auto, never derived from Main or computed by NextMission's
// ascending order.
func (c Campaign) AutoAdvance(n int) (int, bool) {
	v, ok := c.Auto[n]
	return v, ok
}

// forHero is the campaign as a starting hero of kind k plays it: each list of
// Links read into Auto as the variant that admits him (mod.LinkFor). A
// campaign with no list is itself.
func (c Campaign) forHero(k herokind.Kind) Campaign {
	if len(c.Links) == 0 {
		return c
	}
	auto := maps.Clone(c.Auto)
	if auto == nil {
		auto = map[int]int{}
	}
	for n, links := range c.Links {
		if next, ok := mod.LinkFor(links, k); ok {
			auto[n] = next
		}
	}
	c.Auto = auto
	return c.settleChapterZeroSides()
}

// autoGetMissionValue is the SAV Campaign+0x110 (AutoGetMission) value a
// mission-context or city-context document carries for mission n: the
// scenario's own declared successor (REG-SCN-063: 10's own [Mission10]
// declares 20, and no other stock section declares one at all, mission 20
// and every mission from 30 on returning to the town instead), or the
// original's own no-successor sentinel -1 (0xFFFFFFFF) when the scenario
// declares none. Every writer of this field goes through this one function
// so a section that DID declare a successor for 20 or a >=30 mission is
// honoured here rather than silently overridden by a literal.
func autoGetMissionValue(c Campaign, n int) uint32 {
	if next, ok := c.AutoAdvance(n); ok {
		return uint32(next)
	}
	return 0xFFFFFFFF
}

// routedAutoGet is the AutoGetMission a campaign standing on main mission
// main holds for a value v it is given. A value at or below main sends the
// party back at every mission's end (missionEndTravel), which only a value of
// the file's own may do. The link of a side mission is a mod's and is followed
// at that mission's win, so main's own value stands in its place; a save that
// holds such a link is routed the same way.
func (c Campaign) routedAutoGet(main int, v uint32) uint32 {
	next := int(int32(v))
	if next == -1 || next > main {
		return v
	}
	for n, to := range c.Auto {
		if to == next && !containsMission(c.Main, n) {
			return autoGetMissionValue(c, main)
		}
	}
	for n, links := range c.Links {
		if !containsMission(c.Main, n) && slices.ContainsFunc(links, func(l mod.AutoLink) bool { return l.Mission == next }) {
			return autoGetMissionValue(c, main)
		}
	}
	return v
}

// Offer is the answer to "what follows this mission": the mission number, and
// whether naming it is this tree's own placeholder or the campaign's own.
type Offer struct {
	// Mission is the next main mission.
	Mission int

	// Town reports that the town is what would have decided this, and
	// therefore that Mission is a PLACEHOLDER STANDING IN FOR THE GATE
	// CHOICE rather than an order anything has established.
	//
	// It is true exactly when Mission is one of the missions a building
	// offers — read off Campaign.Offered, never off a mission number
	// compared against a literal here.
	Town bool
}

// NextMission answers the mission this tree offers once mission n is won: the
// next main mission the registry declares, ascending.
//
// THE ORDER IS AUTHORED AND THE FLAG SAYS HOW MUCH OF IT IS. Nobody has read
// the original's mission-advance routine — AI-CENSUS-048's own confidence line
// says the ordering by number is not a read of it — so ascending order is
// OURS. What the file does establish is where the town takes over: the missions
// no building offers are the ones the town cannot have handed out, and on a
// stock scenario those are exactly the two the owner reports are played before
// the town is ever reached. Below that boundary the successor is the campaign's
// own and this tree agrees with it; at or above it, Offer.Town is set and the
// number returned is scaffolding.
//
// A SIDE MISSION'S SUCCESSOR IS THE NEXT MAIN ONE, because a side mission is
// not a step of the campaign — it is something a building offered beside one —
// so finishing it advances nothing and the ladder continues from where it was.
//
// The second result is false when n is at or past the last main mission the
// registry declares, and for a campaign that declares none at all.
func (c Campaign) NextMission(n int) (Offer, bool) {
	for _, m := range c.Main {
		if m <= n {
			continue
		}
		return Offer{Mission: m, Town: c.offers(m)}, true
	}
	return Offer{}, false
}

// offers reports whether any building's list names mission n.
func (c Campaign) offers(n int) bool {
	i := sort.SearchInts(c.Offered, n)
	return i < len(c.Offered) && c.Offered[i] == n
}

// opensTown is the one answer to "does the win of main mission n open a
// town": the next main mission, where a building offers it. next is the
// successor n's own section declares, or -1 (AutoGetMission's none); a
// declared successor follows n and no town opens. Any other win of a bank
// campaign opens the world map, its missions' town.
func (c Campaign) opensTown(n int) (town Offer, next int, ok bool) {
	a := c.after(n, n, false)
	if a.declared {
		return Offer{}, a.successor, false
	}
	if c.BankMissions > 0 {
		return a.offer, -1, true
	}
	if a.town || (a.offered && a.offer.Town) {
		return a.offer, -1, true
	}
	return Offer{}, -1, false
}

// TownBegins is the lowest mission any building offers, and whether there is
// one: the boundary between the prologue the campaign plays before a town and
// the part a town drives.
//
// IT IS A READ AND NOT A CONSTANT. Missions 10 and 20 are the answer on a
// stock scenario, and they are the answer because no building names them —
// not because this function knows their numbers.
func (c Campaign) TownBegins() (int, bool) {
	// Chapter 0's sides never mark where the town begins.
	i := slices.IndexFunc(c.Offered, func(n int) bool { return !isChapterZeroSide(n) })
	if c.TownBoundary > 0 && (i < 0 || c.TownBoundary < c.Offered[i]) {
		return c.TownBoundary, true
	}
	if i < 0 {
		return 0, false
	}
	return c.Offered[i], true
}

// routeTown is the town the wins from the first mission on lead to, the
// automatic links of Auto followed (winRoute), else the first main mission
// from TownBegins on.
func (c Campaign) routeTown() (int, bool) {
	begins, ok := c.TownBegins()
	at := slices.IndexFunc(c.Main, func(n int) bool { return n >= begins })
	if !ok || at < 0 {
		return 0, false
	}
	if at > 0 {
		n := c.Main[0]
		for range c.Main {
			_, _, offer, ok := c.winRoute(n, n)
			if !ok {
				break
			}
			if n = offer.Mission; offer.Town {
				return n, true
			}
		}
	}
	return c.Main[at], true
}

// settleChapterZeroSides moves each side mission 1 to 9 named in a chapter's
// building lists into the first town's chapter (routeTown), so the ordinary
// offer path hands it out in the first town reached. An inn entry moves with
// its NPC; no town, no move.
func (c Campaign) settleChapterZeroSides() Campaign {
	target, ok := c.routeTown()
	if !ok || c.sideTown == target {
		return c
	}
	c.sideTown = target
	c.movedSides = slices.DeleteFunc(slices.Clone(c.movedSides), func(s movedSide) bool { return s.from <= target })
	for i := range c.movedSides {
		c.movedSides[i].to = target
	}
	chapters := maps.Clone(c.Chapters)
	dest := chapters[target]
	dest.Mission = target
	dest.Inn, dest.InnNPC = slices.Clone(dest.Inn), slices.Clone(dest.InnNPC)
	dest.Shop, dest.School = slices.Clone(dest.Shop), slices.Clone(dest.School)
	moved := false
	give := func(list *[]int, side int) {
		if !slices.Contains(*list, side) {
			*list = append(*list, side)
		}
	}
	strip := func(list []int, into *[]int) []int {
		var out []int
		for _, m := range list {
			if isChapterZeroSide(m) {
				give(into, m)
				moved = true
				continue
			}
			out = append(out, m)
		}
		return out
	}
	for _, n := range slices.Sorted(maps.Keys(c.Chapters)) {
		if n == target {
			continue
		}
		ch := chapters[n]
		if n > target {
			for _, m := range slices.Concat(ch.Inn[:min(len(ch.Inn), len(ch.InnNPC))], ch.Shop, ch.School) {
				if isChapterZeroSide(m) && !slices.ContainsFunc(c.movedSides, func(s movedSide) bool { return s.side == m }) {
					c.movedSides = append(c.movedSides, movedSide{side: m, from: n, to: target})
				}
			}
		}
		var inn, npc []int
		for i, m := range ch.Inn {
			switch {
			case i < len(ch.InnNPC) && isChapterZeroSide(m):
				// The pair goes behind the last one that is whole: a mission or
				// a visitor without the other stays behind it.
				if at := min(len(dest.Inn), len(dest.InnNPC)); !slices.Contains(dest.Inn[:at], m) {
					dest.Inn, dest.InnNPC = slices.Insert(dest.Inn, at, m), slices.Insert(dest.InnNPC, at, ch.InnNPC[i])
				}
				moved = true
			default:
				inn = append(inn, m)
				if i < len(ch.InnNPC) {
					npc = append(npc, ch.InnNPC[i])
				}
			}
		}
		if len(ch.InnNPC) > len(ch.Inn) {
			npc = append(npc, ch.InnNPC[len(ch.Inn):]...)
		}
		ch.Inn, ch.InnNPC = inn, npc
		ch.Shop, ch.School = strip(ch.Shop, &dest.Shop), strip(ch.School, &dest.School)
		chapters[n] = ch
	}
	if !moved {
		return c
	}
	chapters[target] = dest
	c.Chapters = chapters
	if rows, layered := c.Towns.tavernRows(); layered {
		book, catalog := *c.Towns, *c.Towns.catalog
		catalog.Offers = slices.Clone(rows)
		for i, r := range rows {
			if r.Kind == town.OfferMission && isChapterZeroSide(r.Topic) && !book.addedOffers[town.TavernTable.Key(r)] {
				catalog.Offers[i].Stages = []int{target}
			}
		}
		book.catalog = &catalog
		c.Towns = &book
	}
	return c
}

// movedSide is a side mission 1 to 9 a later chapter from listed, which the
// town of chapter to offers instead.
type movedSide struct{ side, from, to int }

// movedSideWarnings names each of them for the author of the campaign whose
// registry is at.
func (c Campaign) movedSideWarnings(at mod.Source) mod.Warnings {
	var out mod.Warnings
	for _, s := range c.movedSides {
		err := at.Errorf("mission %d is listed by chapter %d, but a mission numbered 1 to 9 is offered in the first town (chapter %d); "+
			"for a later town take it off the list and add the mission in mods.toml under another number with a town row", s.side, s.from, s.to)
		out = append(out, mod.Refuse("editor.mod.warn.zeroside", err, s.side, s.from, s.to))
	}
	return out
}

// FirstMission is the lowest main mission the registry declares, the one a
// new campaign opens (REG-SCN-063: the stock scenario's first section is
// [Mission10]), and whether the registry declares any.
func (c Campaign) FirstMission() (int, bool) {
	if len(c.Main) == 0 {
		return 0, false
	}
	return c.Main[0], true
}

// townGrants reports whether any chapter's AddHero array names companion npc.
// Town activation is that array's one consumer (REG-SCN-098, HERO-JOIN-127),
// so every value it carries is a companion a town grants.
func (c Campaign) townGrants(npc int) bool {
	_, ok := newTownInstall(nil, data.BodyList{}, c, nil).joins().townRow(-1, npc)
	return ok
}

// LoadCampaign reads the scenario registry out of the container filesystem.
//
// It stands beside LoadNPCDefs (table.go) and for its reason: the file lives
// in the campaign container, and a tool pointed at one archive must be able to
// read this without being handed a whole install.
func LoadCampaign(fsys *vfs.FS) (Campaign, error) {
	r, err := readRegistry(fsys, ScenarioRegistry, true)
	if err != nil {
		return Campaign{}, err
	}
	campaign := ReadCampaign(r)
	campaign.worldMap = readWorldMapCatalog(fsys)
	if data := campaign.worldMap.data; data != nil {
		for mission, object := range data.Missions {
			if object >= 0 && object < len(data.Objects) {
				if campaign.MapObjects == nil {
					campaign.MapObjects = make(map[int]int)
				}
				campaign.MapObjects[mission] = object
			}
		}
	}
	return campaign, nil
}

// ReadCampaign is LoadCampaign over a registry ALREADY PARSED, and it is what
// LoadCampaign is defined in terms of — so the whole of what this package makes
// of a scenario registry is decidable against bytes a test builds, with no
// archive and no install anywhere near it.
//
// A nil registry, one holding no mission section, or one whose sections carry
// none of the three keys, each yields the zero Campaign rather than an error.
// None of those is a malformed file: it is a scenario this tree can say less
// about, and the front end's own answer to saying less is to name no next
// mission rather than to refuse to start.
func ReadCampaign(r *reg.Reg) Campaign {
	var c Campaign
	if r == nil || r.Root == nil {
		return c
	}
	for _, section := range r.Root.Children {
		if !section.Dir {
			continue
		}
		if namefold.ArchiveEqual(section.Name, generalSection) {
			c.Declared = int(sectionInt(section, totalMissionsKey))
			c.MercenaryCount = sectionIntSlice(section, mercenaryCountKey)
			continue
		}
		n, ok := sectionMission(section.Name)
		if !ok {
			continue
		}
		if sectionInt(section, "LastMission") != 0 {
			if c.Last == nil {
				c.Last = make(map[int]bool)
			}
			c.Last[n] = true
		}
		if object := int(sectionInt(section, mapObjectKey)); object != 0 {
			if c.MapObjects == nil {
				c.MapObjects = make(map[int]int)
			}
			c.MapObjects[n] = object
		}
		if v, ok := sectionIntOK(section, autoGetMissionKey); ok && v != -1 {
			if c.Auto == nil {
				c.Auto = make(map[int]int)
			}
			c.Auto[n] = int(v)
		}
		// THE CHAPTER IS READ FROM THE SAME SECTION IN THE SAME PASS and is not
		// derived from anything above it. The loop over the three keys just above
		// builds a SET and drops the order, the sentinel and the duplicates; this
		// keeps all three, per building, because that is what a town screen has to
		// show.
		if ch, ok := readChapter(section, n); ok {
			if c.Chapters == nil {
				c.Chapters = make(map[int]Chapter)
			}
			c.Chapters[n] = ch
		}
	}
	// The mission sets are campaignset's: the offer keys are read together
	// and merged, zero being the sentinel of an NPC with nothing to give.
	nums := campaignset.Read(r)
	c.Main, c.Side, c.Offered = nums.Main, nums.Side, nums.Offered
	return c.settleChapterZeroSides()
}

func (c Campaign) withModMissions(d mod.MissionData) (Campaign, error) {
	retained := map[int]int{}
	for i, main := range c.Main {
		last := main
		if i+1 < len(c.Main) {
			last = c.Main[i+1]
		}
		for _, side := range candidateSides(c.chapter(main)) {
			retained[side] = max(retained[side], last)
		}
	}
	if err := d.ValidateCampaign(c.Main, c.Side, c.Offered, c.Auto, retained); err != nil {
		return Campaign{}, err
	}
	c.Auto, c.Chapters, c.Side, c.Links = maps.Clone(c.Auto), maps.Clone(c.Chapters), slices.Clone(c.Side), maps.Clone(c.Links)
	c.TownAfter = maps.Clone(c.TownAfter)
	if c.TownAfter == nil {
		c.TownAfter = map[int]bool{}
	}
	if c.Auto == nil {
		c.Auto = map[int]int{}
	}
	if c.Chapters == nil {
		c.Chapters = map[int]Chapter{}
	}
	linked := map[int]bool{}
	for _, m := range d.Missions {
		for _, l := range m.AutoLinks() {
			linked[l.Mission] = true
		}
	}
	for _, m := range d.Missions {
		if !m.Campaign() {
			continue
		}
		added := !c.holds(m.Number)
		if added {
			c.Side = append(c.Side, m.Number)
		}
		if m.SetsLink() {
			delete(c.TownAfter, m.Number)
			delete(c.Auto, m.Number)
			delete(c.Links, m.Number)
			if len(m.Links) != 0 {
				if c.Links == nil {
					c.Links = map[int][]mod.AutoLink{}
				}
				c.Links[m.Number] = slices.Clone(m.Links)
			} else if *m.AutoGetMission != -1 {
				c.Auto[m.Number] = *m.AutoGetMission
			}
		}
		if m.Payment != nil {
			ch := c.Chapters[m.Number]
			ch.Mission, ch.Payment = m.Number, *m.Payment
			c.Chapters[m.Number] = ch
		}
		// A mission a town hands out that no link reaches and with no link of
		// its own is a side mission: its win returns to the town it was taken
		// in (DIV-5612). A link into it keeps the ordinary route.
		handed := added && !m.SetsLink() && slices.Contains(d.HandedOut, m.Number) && !linked[m.Number]
		_, automatic := c.AutoAdvance(m.Number)
		if automatic = automatic || len(c.Links[m.Number]) != 0; (added || m.SetsLink()) && !automatic && !handed {
			c.TownAfter[m.Number] = true
		}
	}
	c.missionTowns = map[int][]int{}
	// Every starting hero's links lead to the towns a mission belongs to.
	for _, k := range herokind.PictureOrder {
		h := c.forHero(k)
		for _, root := range c.Main {
			path, _, offer, ok := h.winRoute(root, root)
			if !ok {
				continue
			}
			if offer.Town {
				for _, mission := range path {
					if !slices.Contains(c.missionTowns[mission], offer.Mission) {
						c.missionTowns[mission] = append(c.missionTowns[mission], offer.Mission)
					}
				}
			}
			if h.after(path[len(path)-1], root, false).town && (c.TownBoundary == 0 || offer.Mission < c.TownBoundary) {
				c.TownBoundary = offer.Mission
			}
		}
	}
	slices.Sort(c.Side)
	c.Shown = nil
	for _, m := range d.Missions {
		if n, ok := testPlayMapNumber(m); ok {
			if c.Shown == nil {
				c.Shown = map[int]int{}
			}
			c.Shown[m.Number] = n
		}
	}
	// The mods' links may lead past the town the registry's own lead to.
	return c.settleChapterZeroSides(), nil
}

// shown is the number the player's text names mission n by: the map's own
// number for the editor's test play mission, else n itself.
func (c Campaign) shown(n int) int {
	if s, ok := c.Shown[n]; ok {
		return s
	}
	return n
}

// holds reports that the campaign names mission n: as a section or in a
// building's list. A mod's campaign mission of any other number is one the
// mod adds.
func (c Campaign) holds(n int) bool {
	return slices.Contains(c.Main, n) || slices.Contains(c.Side, n) || slices.Contains(c.Offered, n)
}

// advances reports that the win of mission completed moves a campaign that
// stands on main mission main: a main mission not behind it. The win of a
// side mission, or of an earlier main one, leaves the town where it stands.
func (c Campaign) advances(completed, main int) bool {
	return completed >= main && containsMission(c.Main, completed)
}

type campaignAfter struct {
	// declared says the mission's own section names a successor; successor
	// is that number, whatever it is.
	declared  bool
	successor int
	record    int
	follow    bool
	announce  bool
	offer     Offer
	offered   bool
	town      bool
	walk      Offer
	walkOK    bool
	screen    winRoute
}

type campaignExit struct {
	successor int
	stage     int32
	done      bool
	open      bool
	// unmapped marks a successor the world map registry gives no entry: it
	// resolves as index 0, the town.
	unmapped bool
}

// after decides the successor, record and town offer of a win. Restored
// records retain their adjacent-main rule; fresh records use campaign order.
func (c Campaign) after(n, main int, restored bool, exit ...campaignExit) campaignAfter {
	a := campaignAfter{}
	if len(exit) != 0 {
		e := exit[0]
		switch {
		case e.successor < 0:
			a.screen = winStay
		case c.TerminalMission(n, e.stage) && e.done:
			a.screen = winEnding
		case e.successor > 0 && e.unmapped && e.open:
			a.screen = winTown
		case e.successor > 0:
			a.screen = winMission
		case e.open:
			a.screen = winTown
		}
	}
	a.walk, a.walkOK = c.NextMission(main)
	if next, ok := c.AutoAdvance(n); ok {
		a.declared, a.successor, a.record, a.follow, a.announce = true, next, next, true, true
		return a
	}
	a.town = c.TownAfter[n]
	a.walk.Town = a.walkOK && (a.walk.Town || a.town)
	a.offer, a.offered = c.NextMission(n)
	if a.town {
		a.follow, a.announce = true, true
		if a.walkOK {
			a.record = a.walk.Mission
		}
	} else if c.advances(n, main) {
		a.record = n
		if next, ok := c.NextMission(n); ok {
			a.record = next.Mission
		}
	}
	if restored && n == main {
		a.record = 0
		if next := n + mainMissionStride; containsMission(c.Main, next) {
			a.record = next
		}
	}
	if a.town {
		a.offer, a.offered = Offer{Mission: main, Town: true}, true
		if containsMission(c.Main, a.record) && a.record >= main {
			a.offer.Mission = a.record
		}
	}
	return a
}

// winRoute walks the win of mission n while the campaign stands on main
// mission main: path is the missions the sections lead through, n first
// (AutoAdvance), and stands the main mission the campaign stands on at the
// last of them. offer is what follows there (NextMission), and opens the
// town where the last mission's win is set to (TownAfter). ok is false where
// no main mission follows, and for sections that lead round without end.
func (c Campaign) winRoute(n, main int) (path []int, stands int, offer Offer, ok bool) {
	for range len(c.Main) + len(c.Side) + 1 {
		path = append(path, n)
		a := c.after(n, main, false)
		if !a.declared {
			return path, main, a.walk, a.walkOK
		}
		next := a.successor
		if containsMission(c.Main, next) {
			main = next
		}
		n = next
	}
	return path, main, Offer{}, false
}

// readChapter is one section's town data, and whether the section carries
// any.
//
// A SECTION WITH NONE OF THE SIX KEYS YIELDS NOTHING, so Chapters holds the
// town chapters rather than every mission — 13 of the shipped 24 sections carry
// a building key at all. The test is on the KEYS and not on the mission number:
// a chapter is a section that says something about a building, which is a fact
// about the file, where "a multiple of ten" would be this tree deciding.
func readChapter(section *reg.Node, n int) (Chapter, bool) {
	ch := Chapter{
		Mission:         n,
		InnNPC:          sectionIntSlice(section, innNPCKey),
		Inn:             sectionIntSlice(section, innMissionKey),
		Shop:            sectionIntSlice(section, shopMissionKey),
		School:          sectionIntSlice(section, tcMissionKey),
		ShopMin:         int(sectionInt(section, shopMinKey)),
		ShopMax:         int(sectionInt(section, shopMaxKey)),
		Payment:         int(sectionInt(section, paymentKey)),
		AddHero:         sectionIntSlice(section, addHeroKey),
		Mercenaries:     sectionIntSlice(section, mercenariesKey),
		EnableMercenary: sectionIntSlice(section, enableMercenaryKey),

		TextDocuments:    sectionIntSlice(section, addTextDocumentKey),
		PictureDocuments: sectionIntSlice(section, addPictureDocumentKey),
	}
	empty := len(ch.InnNPC) == 0 && len(ch.Inn) == 0 && len(ch.Shop) == 0 &&
		len(ch.School) == 0 && len(ch.AddHero) == 0 && len(ch.Mercenaries) == 0 &&
		len(ch.EnableMercenary) == 0 && ch.ShopMin == 0 && ch.ShopMax == 0 && ch.Payment == 0 &&
		len(ch.TextDocuments) == 0 && len(ch.PictureDocuments) == 0
	return ch, !empty
}

// sectionIntSlice is sectionInts widened to int, keeping every element the file
// holds — the zero sentinel included, since Chapter's own doc says why.
func sectionIntSlice(section *reg.Node, key string) []int {
	src := sectionInts(section, key)
	if len(src) == 0 {
		return nil
	}
	out := make([]int, len(src))
	for i, v := range src {
		out[i] = int(v)
	}
	return out
}

// sectionMission is the mission number a section name yields, and whether it
// yields one at all: the literal "Mission" folded case-insensitively, then a
// positive decimal integer and nothing else.
//
// The fold is the registry's own — reg's lookup compares names that way — and
// the parse is strconv.Atoi, exactly as WithMissions parses a map's stem
// (maplist.go), so neither place invents a second idea of what a mission
// number looks like.
func sectionMission(name string) (int, bool) {
	return campaignset.SectionNumber(name)
}

// sectionInts is every integer a section's key holds, whichever of the two
// shapes it is written in.
//
// BOTH SHAPES ARE THE FILE'S OWN AND NEITHER IS THE ODD ONE OUT. A stock
// scenario writes InnMission as a bare integer in six sections and as an array
// in the other seven, so a reader that handled one shape would silently read
// half the campaign's offers as nothing at all — which is a hole that draws no
// error and shows up only as a boundary in the wrong place.
func sectionInts(section *reg.Node, key string) []int32 {
	return campaignset.Ints(section, key)
}

// sectionIntOK is a section's key as a single integer, and whether the key
// is present as one at all.
func sectionIntOK(section *reg.Node, key string) (int32, bool) {
	n := section.Child(key)
	if n == nil || n.Type != reg.TypeInt || n.Dir {
		return 0, false
	}
	return n.Int, true
}

// sectionInt is a section's key as a single integer, and zero where it is
// absent or is not one.
func sectionInt(section *reg.Node, key string) int32 {
	v, _ := sectionIntOK(section, key)
	return v
}

// maxCampaignMission is the highest main mission a mod's own campaign may
// name: the mercenary tables stop at mission 150.
const maxCampaignMission = 150

// modCampaign reports whether a mod serves the campaign's own scenario
// registry, so the campaign read for this front end is the mod's.
func (f *FrontEnd) modCampaign() bool {
	if f == nil || f.Campaign.Err() != nil {
		return false
	}
	_, _, ok := modSource(f.Archives, ScenarioRegistry)
	return ok
}

// isChapterZeroSide reports whether n is a side mission of chapter 0: 1 to 9.
func isChapterZeroSide(n int) bool { return n > 0 && n < mainMissionStride }

// checkModCampaignFrame refuses a mod's own campaign outside the frame the
// original campaign plays in: main missions numbered by tens from 10 to 150,
// starting at mission 10, and side missions 1 to 9 (chapter 0).
func checkModCampaignFrame(a *Archives, c Campaign) error {
	if modID, file, ok := modSource(a, ScenarioRegistry); ok {
		at := mod.Source{Mod: modID, File: file}
		for _, n := range c.Main {
			if n > maxCampaignMission {
				return at.Errorf("mission %d is above %d; a mod campaign's main missions are 10, 20, ... %d",
					n, maxCampaignMission, maxCampaignMission)
			}
		}
		for _, n := range c.Side {
			if !isChapterZeroSide(n) {
				return at.Errorf("mission %d is not a multiple of 10; a mod campaign's main missions are 10, 20, ... %d and its side missions 1 to 9",
					n, maxCampaignMission)
			}
		}
		if len(c.Main) == 0 {
			return at.Errorf("no main mission is declared; a mod campaign starts at mission 10")
		}
		if c.Main[0] != 10 {
			return at.Errorf("mission %d is the first main mission; a mod campaign starts at mission 10", c.Main[0])
		}
	}
	if modID, file, ok := modSource(a, globalMapRegistry); ok && c.worldMap != nil && c.worldMap.data != nil {
		at := mod.Source{Mod: modID, File: file}
		for _, n := range slices.Sorted(maps.Keys(c.worldMap.data.Missions)) {
			if n > maxCampaignMission {
				return at.Errorf("mission %d is above %d; a mod campaign's main missions are 10, 20, ... %d",
					n, maxCampaignMission, maxCampaignMission)
			}
			if n%mainMissionStride != 0 && !isChapterZeroSide(n) {
				return at.Errorf("mission %d is not a multiple of 10; a mod campaign's main missions are 10, 20, ... %d and its side missions 1 to 9",
					n, maxCampaignMission)
			}
		}
	}
	return nil
}

// checkModCampaignTowns refuses a mod's own campaign whose towns layer adds a
// second town: the frame holds one town.
func checkModCampaignTowns(a *Archives, d mod.TownData, book *townBook) error {
	if _, _, ok := modSource(a, ScenarioRegistry); !ok || book == nil {
		return nil
	}
	if len(book.chapterTowns()) <= 1 {
		return nil
	}
	for _, r := range d.Records {
		if r.Off || r.Entry.ID == chapterTown {
			continue
		}
		return r.Errorf("town %d is a second town; a mod campaign has one town", r.Entry.ID)
	}
	return d.First().Errorf("the town catalog has more than one town; a mod campaign has one town")
}
