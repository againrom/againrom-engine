package mod

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"againrom/pkg/formats/alm"
	"againrom/pkg/herokind"
	"againrom/pkg/locale"
	"againrom/pkg/namefold"
	"againrom/pkg/town"
)

// The kinds of a mission declaration. A guest mission is a new mission a
// guest party plays between a win and the town it opens; a replacing mission
// is a campaign mission of the install played on the mod's map. A Mission
// whose Kind is empty is a guest mission.
const (
	MissionGuest    = "guest"
	MissionReplace  = "replace"
	MissionCampaign = "campaign"
)

// CarryJoin is the one carry rule: the guest member joins the party through
// the next town's own grant of that companion.
const CarryJoin = "join"

// The passages a mission row names: the road on the world map, the
// mission's text alone, or no screen at all.
const (
	PassageMap   = "map"
	PassageBrief = "brief"
	PassageNone  = "none"
)

// Passages are the values of a row's passage, in the order the docs list them.
var Passages = []string{PassageMap, PassageBrief, PassageNone}

// The briefing screens a mission row names before its passage: none, or the
// briefing scroll over the world map.
const (
	BriefingNone   = "none"
	BriefingScroll = "scroll"
)

// BriefingScreens are the values of a row's briefing-screen.
var BriefingScreens = []string{BriefingNone, BriefingScroll}

// Bounds of a mission declaration.
const (
	maxMissionNumber = 65535
	maxMissionGold   = 1_000_000
	// MaxMissionNumber is the highest number a mission row runs as.
	MaxMissionNumber = maxMissionNumber
	// MaxMissionPayment is the highest Payment a mission row may state.
	MaxMissionPayment = maxMissionGold
	// MaxMissionTexts bounds the files a mission's text directory may hold,
	// dialogs, tips and briefing together, against a folder named by mistake.
	MaxMissionTexts = 4096
	// MaxGuestParty bounds the members of a guest party.
	MaxGuestParty = 8
	// MaxGuestLevel is the highest level a guest party member may take: the
	// four forty-mission bands of the campaign's tier rows (HERO-JOIN-120).
	MaxGuestLevel = 4
	// maxGuestArmour is the armour and jewellery cells of a definition row.
	maxGuestArmour = 8
	// langToken in a path is replaced by the language the game runs in.
	langToken = "{lang}"
)

// missionTextName is the name of a file a mission's text directory serves.
var missionTextName = regexp.MustCompile(`^[a-z0-9_]{1,32}\.txt$`)

// ReportPlaces are the room pages a mission's report may name: the rooms
// whose entry steps play a waiting report.
var ReportPlaces = []string{"tavern", "inn"}

// Mission is one mission a mod declares: it runs as mission Number with the
// map Map and the texts of Texts, both inside the mod folder. A guest mission
// (Kind MissionGuest) plays after the player wins mission After: a main
// mission whose win opens a town, or another guest mission, which makes the
// two one chain that ends in that town. Its party is the main party
// (MainParty), companion Guest, who joins as she ended the mission (Carry),
// or the members of Party; Gold is a guest party's purse. A replacing mission
// (Kind MissionReplace) is the install's campaign mission Number, reached and
// continued as the campaign does; only its map and texts are the mod's.
type Mission struct {
	Mod  string
	File string
	Line int

	Kind    string
	Key     string
	Number  int
	Map     string
	Texts   string
	Title   string
	Brief   string
	After   int
	Guest   int
	Chapter int
	Gold    int
	Carry   string
	// Report names the dialogue file of the map's dialogue folder that the
	// town plays once after the mission's win; ReportPlace is the room page
	// it plays in, empty for the town's talk room; ReportLine declares Report.
	Report      string `json:",omitempty"`
	ReportPlace string `json:",omitempty"`
	ReportLine  int    `json:",omitempty"`
	// ReportPlaceLine declares ReportPlace.
	ReportPlaceLine int `json:"-"`
	// TitleKey and BriefKey are the text keys the row's title and briefing
	// cite; Title and Brief are their text in the row's language.
	TitleKey string `json:",omitempty"`
	BriefKey string `json:",omitempty"`
	// Campaign rows may replace routing and payment without replacing a map.
	// AutoGetMission is the number form; Links is the list form, one mission
	// for each starting hero (LinkFor), and leaves AutoGetMission nil.
	AutoGetMission *int       `json:",omitempty"`
	Links          []AutoLink `json:",omitempty"`
	AutoLine       int        `json:",omitempty"`
	AfterLine      int        `json:"-"`
	Payment        *int       `json:",omitempty"`
	MainParty      bool       `json:",omitempty"`
	// Passage is how the win before the mission leads into it: PassageMap,
	// PassageBrief or PassageNone; empty is the default the game decides.
	Passage string `json:",omitempty"`
	// BriefingScreen is the screen the passage draws first: BriefingNone or
	// BriefingScroll; empty is BriefingNone.
	BriefingScreen string `json:",omitempty"`
	// RoadFrom forces the road origin of the mission to that mission's
	// point for the whole party, whatever the locations say; 0 is none.
	RoadFrom int `json:",omitempty"`
	// RoadLine declares the first of RoadKeys.
	RoadLine int `json:"-"`
	// MapPoint is the mission's world-map point, as a town's map-point
	// states it; a number the registry places keeps the registry's point.
	MapPoint *town.MapPoint `json:",omitempty"`
	// RouteColor names the colour of the road to the mission from
	// RouteColors; empty takes its party's (RoadColor).
	RouteColor string `json:",omitempty"`

	// Class and Sex name the starting heroes a guest mission plays for, as
	// herokind.Parse reads them; both empty is every hero. Missions after one
	// win whose heroes do not overlap are its alternatives (Heroes).
	Class, Sex string

	// Party are the members of a guest party declared as data; empty for
	// the guest form above. PartyLine is the line that declares them.
	Party     []GuestMember
	PartyLine int

	// Adjust are the characters the mission's fresh start changes, with
	// the line that declares them.
	Adjust     []Adjustment `json:",omitempty"`
	AdjustLine int          `json:",omitempty"`

	// Off switches the mission of Number off, and false with a line back on.
	Off     bool
	OffLine int

	language string
	// mapTemplate is the declared map path that holds langToken, and
	// textsTemplate the declared texts path, before langToken was replaced.
	mapTemplate, textsTemplate string
	// byName marks a replacing mission the file form declares: a map whose
	// file name is the mission number (readMissionMaps).
	byName bool

	// Carried are other files of the mod a test play writes beside the mission,
	// keyed by their path in the mod.
	Carried map[string][]byte `json:",omitempty"`

	// MapBytes and TextFiles are the map and the text files as read from the
	// mod folder when the mod loaded. TextFiles is keyed by file name.
	MapBytes  []byte
	TextFiles map[string][]byte
	// OtherLanguageTexts names the TextFiles read from the other language.
	OtherLanguageTexts map[string]bool
	// DialogueFiles are the map's interactive dialogue files, keyed by name
	// without the extension, as read from the mod folder.
	DialogueFiles map[string][]byte
}

// GuestMember is one member of a guest party: a character of the character
// catalog at a level, built from his own row with the cells the RowGear names
// in place of the row's (Armour replaces all eight armour cells, an empty
// name empties the cell), then wearing its Wear and taking its Pack.
type GuestMember struct {
	MainClass string `json:",omitempty"`
	MainSex   string `json:",omitempty"`
	// Character is the catalog key: npc<n> for a record of the install's
	// npc.reg, or the key of a mod's [[character]].
	Character string
	// Hero is the member that is the waiting party's own starting hero as
	// he stands; it names no character and takes no level or gear.
	Hero bool
	// Level is the tier, 1 to MaxGuestLevel; 0 keeps the character's own.
	Level int
	RowGear
	// Skills, when GuestSkills, opens the mission with every skill of the
	// member at the rules' cap; 0 keeps the member's own.
	Skills int
	// Spells, when GuestSpellsAll, opens the mission with every spell the
	// member can learn in his book; empty keeps the member's own.
	Spells string
	// Gear, when one of GuestGears, opens the mission with the member in
	// that kit: the best equipment the item tables hold for his class, or the
	// equipment cells of one of his Humans rows; empty keeps the member's own.
	Gear string
}

const (
	// GuestGearBest is the gear value of the best equipment the item tables
	// hold for the member's class; the other values of GuestGears are the
	// kits of his Humans rows.
	GuestGearOwn       = "own"
	GuestGearStarting  = "starting"
	GuestGearMonastery = "monastery"
	GuestGearPrisoner  = "prisoner"
	GuestGearBest      = "best"
	// GuestSkills is the one value the skills key of a party member takes.
	GuestSkills = 100
	// GuestSpellsAll is the one value the spells key of a party member takes.
	GuestSpellsAll = "all"
)

// ID is the member's name in a party: the character's key, or the hero's
// word.
func (g GuestMember) ID() string {
	if g.Hero {
		return "hero"
	}
	return g.Character
}

// RoadKeys are the keys of m that ask for a road, a text screen or a scroll
// before it opens. "none" asks for nothing.
func (m Mission) RoadKeys() (keys []string) {
	if m.Passage != "" && m.Passage != PassageNone {
		keys = append(keys, "passage")
	}
	if m.RoadFrom > 0 {
		keys = append(keys, "road-from")
	}
	if m.BriefingScreen != "" && m.BriefingScreen != BriefingNone {
		keys = append(keys, "briefing-screen")
	}
	return keys
}

// MissionData is the missions the mods of a set declare, in load order, with
// the load order the mods state.
type MissionData struct {
	Missions []Mission
	// Points are the [[mission-point]] tables. They are no missions: what
	// looks for a mission's row does not see them. PointOf reads both.
	Points []MissionPoint
	Order  Precedence
	// Requires maps each enabled mod id to the enabled mod ids it requires.
	Requires Precedence
	// OwnOrder maps each enabled mod id to the ids of that mod and of every
	// mod it requires, in the order they load when they alone are enabled.
	OwnOrder map[string][]string
	// HandedOut are the mission numbers a shop, school or tavern row of the
	// mods' towns hands out; an added campaign mission named here is reached
	// without an automatic link. The game sets it from the towns file.
	HandedOut []int
	// Covered are the campaign missions with a map whose number another mod's
	// row took: a save made on such a map still opens on it.
	Covered []Mission

	// maps are the file form's replacing missions, in load order, until
	// Listed joins them to the rows.
	maps []missionMap
	// loads are the mods that give a mission's point, in load order.
	loads []string
}

// Empty reports that no mod declares a mission or moves one's point.
func (d MissionData) Empty() bool {
	return len(d.Missions) == 0 && len(d.maps) == 0 && len(d.Points) == 0
}

// MapMods returns the distinct mod ids that own a mission map in d.
func (d MissionData) MapMods() []string {
	var out []string
	seen := map[string]bool{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, m := range d.Missions {
		if len(m.MapBytes) > 0 {
			add(m.Mod)
		}
	}
	for _, m := range d.maps {
		if len(m.MapBytes) > 0 {
			add(m.Mod)
		}
	}
	return out
}

// WithMapBytes returns a copy of d with transform applied to each map's bytes.
func (d MissionData) WithMapBytes(transform func(m Mission) []byte) MissionData {
	out := d
	if len(out.Missions) > 0 {
		out.Missions = slices.Clone(out.Missions)
		for i := range out.Missions {
			if len(out.Missions[i].MapBytes) > 0 {
				out.Missions[i].MapBytes = transform(out.Missions[i])
			}
		}
	}
	if len(out.maps) > 0 {
		out.maps = slices.Clone(out.maps)
		for i := range out.maps {
			if len(out.maps[i].MapBytes) > 0 {
				out.maps[i].MapBytes = transform(out.maps[i].Mission)
			}
		}
	}
	return out
}

// Heroes is the set of starting heroes the mission plays for.
func (m Mission) Heroes() herokind.Set { return herokind.Named(m.Class, m.Sex) }

// SharesHeroes reports that one starting hero plays both missions.
func (m Mission) SharesHeroes(n Mission) bool { return m.Heroes().Overlaps(n.Heroes()) }

func (m Mission) Campaign() bool { return m.Kind == MissionReplace || m.Kind == MissionCampaign }

// AutoLink is one variant of an AutoGetMission list: the mission a win
// opens for the starting heroes Class and Sex admit, as a guest row's keys
// name them. A variant that names neither is the default: it admits every
// hero no other variant of its list admits.
type AutoLink struct {
	Mission    int
	Class, Sex string `json:",omitempty"`
}

// SetsLink reports that the row sets AutoGetMission: a number, -1 or a list.
func (m Mission) SetsLink() bool { return m.AutoGetMission != nil || len(m.Links) != 0 }

// AutoLinks is the row's AutoGetMission as variants: the list, or the number
// as one default variant; none for -1 or no AutoGetMission.
func (m Mission) AutoLinks() []AutoLink {
	if len(m.Links) != 0 {
		return m.Links
	}
	if m.AutoGetMission != nil && *m.AutoGetMission != -1 {
		return []AutoLink{{Mission: *m.AutoGetMission}}
	}
	return nil
}

// linkHeroes are the starting heroes each variant of links admits: its own
// class and sex, and for the default every hero no other variant admits.
func linkHeroes(links []AutoLink) []herokind.Set {
	sets := make([]herokind.Set, len(links))
	named := herokind.Set(0)
	for i, l := range links {
		if l.Class != "" || l.Sex != "" {
			sets[i] = herokind.Named(l.Class, l.Sex)
			named |= sets[i]
		}
	}
	for i, l := range links {
		if l.Class == "" && l.Sex == "" {
			sets[i] = herokind.Every &^ named
		}
	}
	return sets
}

// LinkFor is the mission a win opens through links for a starting hero of
// kind k: the variant that admits him, chosen as a guest row after a win is
// (herokind.Choose); false where none does.
func LinkFor(links []AutoLink, k herokind.Kind) (int, bool) {
	if i := herokind.Choose(k, linkHeroes(links), -1); i >= 0 {
		return links[i].Mission, true
	}
	return 0, false
}

// LinkFor is the mission the row's win opens for a starting hero of kind k.
func (m Mission) LinkFor(k herokind.Kind) (int, bool) { return LinkFor(m.AutoLinks(), k) }

// HeroLinks is the mission a win leads each starting hero to, by his kind;
// 0 is none.
type HeroLinks [4]int

// One is the one mission the heroes of set are led to; false where they are
// led to different ones and for no hero.
func (h HeroLinks) One(set herokind.Set) (int, bool) {
	next, held := 0, false
	for _, k := range herokind.PictureOrder {
		if !set.Holds(k) {
			continue
		}
		if held && h[k] != next {
			return 0, false
		}
		next, held = h[k], true
	}
	return next, held
}

// For is h of a mission only the heroes of set play: every other hero takes
// the mission of the nearest hero of set, first of his sex, then of his
// class, so that a list states no difference no one meets.
func (h HeroLinks) For(set herokind.Set) HeroLinks {
	out := h
	for _, k := range herokind.PictureOrder {
		for _, near := range [...]herokind.Kind{k, k ^ herokind.MaleMage, k ^ herokind.FemaleFighter, k ^ herokind.FemaleMage} {
			if set.Holds(near) {
				out[k] = h[near]
				break
			}
		}
	}
	return out
}

// Variants is h as an AutoGetMission list: one variant for every hero, one a
// class or one a sex where that tells the missions apart, else one a hero
// in the class whose two heroes differ.
func (h HeroLinks) Variants() []AutoLink {
	var out []AutoLink
	add := func(class, sex string) bool {
		next, one := h.One(herokind.Named(class, sex))
		if one {
			out = append(out, AutoLink{Mission: next, Class: class, Sex: sex})
		}
		return one
	}
	if add("", "") || add("", herokind.Male) && add("", herokind.Female) {
		return out
	}
	out = nil
	for _, class := range []string{herokind.Fighter, herokind.Mage} {
		if !add(class, "") {
			add(class, herokind.Male)
			add(class, herokind.Female)
		}
	}
	return out
}

func (m Mission) GuestParty() bool { return m.Guest != 0 || len(m.Party) != 0 }

// Companion is the npc.reg record the mission lands, whose record joins the
// campaign where the campaign next meets him: Guest, or the one member of a
// party of one installed character with no hero; zero for any other landing.
func (m Mission) Companion() int {
	if m.Guest != 0 {
		return m.Guest
	}
	if len(m.Party) != 1 || m.Party[0].Hero || !installCharacterKey.MatchString(m.Party[0].Character) {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimPrefix(m.Party[0].Character, "npc"))
	if err != nil || n < 1 || n > maxMissionNumber {
		return 0
	}
	return n
}

// Walker names the party that plays the row: PartyMain, or the keys of its
// members in order of their names, joined by commas.
func (m Mission) Walker() string {
	if m.Guest != 0 {
		return InstallCharacterKey(int32(m.Guest))
	}
	if len(m.Party) == 0 {
		return PartyMain
	}
	keys := make([]string, len(m.Party))
	for i, g := range m.Party {
		keys[i] = g.ID()
	}
	slices.Sort(keys)
	return strings.Join(keys, ",")
}

// after is the guest missions that play after mission n is won, for any
// starting hero.
func (d MissionData) after(n int) []Mission {
	var out []Mission
	for _, m := range d.Missions {
		if !m.Campaign() && !m.Off && m.After == n {
			out = append(out, m)
		}
	}
	return out
}

// AfterWin returns the guest mission that plays after mission n is won for a
// starting hero of kind k: a main mission's, or the next link of a chain
// after a guest mission. The hero chooses among the missions after n by
// their class and sex.
func (d MissionData) AfterWin(n int, k herokind.Kind) (Mission, bool) {
	missions := d.after(n)
	sets := make([]herokind.Set, len(missions))
	for i, m := range missions {
		sets[i] = m.Heroes()
	}
	if i := herokind.Choose(k, sets, -1); i >= 0 {
		return missions[i].ForHero(k), true
	}
	return Mission{}, false
}

// Follows reports that a guest mission plays after mission n for some
// starting hero.
func (d MissionData) Follows(n int) bool { return len(d.after(n)) > 0 }

// ByNumber returns the guest mission that runs as mission n.
func (d MissionData) ByNumber(n int) (Mission, bool) {
	for _, m := range d.Missions {
		if !m.Campaign() && !m.Off && m.Number == n {
			return m, true
		}
	}
	return Mission{}, false
}

// Chain is the chain of guest missions m ends: the first link, which plays
// after a main mission's win, through m. A catalog MergeMissions answered
// holds no cycle.
func (d MissionData) Chain(m Mission) []Mission {
	chain := []Mission{m}
	for len(chain) <= len(d.Missions) {
		prev, ok := d.ByNumber(chain[0].After)
		if !ok {
			break
		}
		chain = append([]Mission{prev}, chain...)
	}
	return chain
}

// Replacing returns the mission that replaces the map of campaign mission n.
func (d MissionData) Replacing(n int) (Mission, bool) {
	for _, m := range d.Missions {
		if m.Campaign() && m.Map != "" && !m.Off && m.Number == n {
			return m, true
		}
	}
	return Mission{}, false
}

func (d MissionData) CampaignMission(n int) (Mission, bool) {
	for _, m := range d.Missions {
		if m.Campaign() && !m.Off && m.Number == n {
			return m, true
		}
	}
	return Mission{}, false
}

// Find returns the mission key of mod id.
func (d MissionData) Find(id, key string) (Mission, bool) {
	for _, m := range d.Missions {
		if m.Mod == id && m.Key == key && !m.Off {
			return m, true
		}
	}
	return Mission{}, false
}

// missionField is the one field a mission record sets: a later mod's mission
// of one number replaces the whole mission, since its map, texts and party
// are read together.
const missionField = "mission"

// OwnOrderOf is, for each mod of ordered, the ids of that mod and of every mod
// it requires, in the order they load when they alone are enabled on base.
func OwnOrderOf(ordered []Entry, base string) map[string][]string {
	requires := RequiresOf(ordered)
	out := make(map[string][]string, len(ordered))
	for _, m := range ordered {
		id := m.Manifest.ID
		var set []Entry
		for _, e := range ordered {
			if d := e.Manifest.ID; d == id || requires.After(id, d) {
				set = append(set, e)
			}
		}
		own := make([]string, 0, len(set))
		for _, e := range Order(set, base).Mods {
			own = append(own, e.Manifest.ID)
		}
		out[id] = own
	}
	return out
}

// MergeMissions merges the mods' mission records, in load order, over layer
// 0, which holds no mod mission: a record adds the mission its number names,
// a later mod's record of that number replaces the whole mission when
// load-after orders it after the earlier one, off = true switches the
// mission off and off = false in a whole row switches it back on. The merged
// catalog is refused when two guest missions play after one mission, or when
// guest missions follow each other in a cycle.
// It answers the missions in the order they were first supplied and the
// missions a later mod replaced, then the points of missions a later mod
// moved (mergePoints).
func MergeMissions(d MissionData) (MissionData, []Override, error) {
	patches := make([]Patch[int, Mission], 0, len(d.Missions))
	for _, m := range d.Missions {
		p := Patch[int, Mission]{Source: Source{Mod: m.Mod, File: m.File, Line: m.Line}, Key: m.Number, Off: m.Off}
		if !m.Off {
			p.Fields = append(p.Fields, PatchField{Name: missionField, Line: m.Line})
			mission := m
			p.Apply = func(r *Mission) { *r = mission }
		}
		if m.OffLine != 0 {
			p.Fields = append(p.Fields, PatchField{Name: OffField, Line: m.OffLine})
		}
		patches = append(patches, p)
	}
	l, err := Merge("mission", nil, func(m Mission) int { return m.Number }, patches, d.Order, nil)
	if err != nil {
		return MissionData{}, nil, err
	}
	out := MissionData{Missions: slices.Clone(l.Records), Order: d.Order, Requires: d.Requires, OwnOrder: d.OwnOrder, HandedOut: slices.Clone(d.HandedOut), loads: d.loads}
	moved, err := out.mergePoints(d.Points)
	if err != nil {
		return MissionData{}, nil, err
	}
	for _, m := range d.Missions {
		if !m.Off && m.Campaign() && len(m.MapBytes) != 0 && !slices.ContainsFunc(out.Missions, func(o Mission) bool { return o.Mod == m.Mod && o.Number == m.Number }) {
			out.Covered = append(out.Covered, m)
		}
	}
	if err := out.checkChains(); err != nil {
		return MissionData{}, nil, err
	}
	return out, append(l.Overrides, moved...), nil
}

// checkChains refuses two guest missions after one mission for one starting
// hero and a cycle of guest missions, at the line of the later mission.
func (d MissionData) checkChains() error {
	at := func(m Mission) Source { return Source{Mod: m.Mod, File: m.File, Line: m.Line} }
	for i, m := range d.Missions {
		if m.Campaign() {
			continue
		}
		for _, first := range d.Missions[:i] {
			if !first.Campaign() && first.After == m.After && first.SharesHeroes(m) {
				return refuseSource(at(m), "chainmulti", "mod %q already plays a mission after mission %d%s (mission %d, %s:%d); one mission follows one win",
					first.Mod, m.After, forHeroes(first.Heroes()&m.Heroes()), first.Number, first.File, first.Line)
			}
		}
	}
	for _, m := range d.Missions {
		if err := m.checkParty(); err != nil {
			return err
		}
		if m.Campaign() {
			continue
		}
		hero := func(m Mission) bool { return slices.ContainsFunc(m.Party, func(g GuestMember) bool { return g.Hero }) }
		if prev, ok := d.ByNumber(m.After); ok {
			for _, k := range herokind.PictureOrder {
				if (m.Heroes() & prev.Heroes()).Holds(k) && hero(m.ForHero(k)) && !hero(prev.ForHero(k)) {
					return refuseSource(Source{Mod: m.Mod, File: m.File, Line: m.PartyLine}, "chainhero", "mission %d names the hero, and mission %d before it in the chain does not; the hero enters a chain at its first link (%s)", m.Number, prev.Number, k.String())
				}
			}
		}
		seen := []int{m.Number}
		for cur := m; ; {
			prev, ok := d.ByNumber(cur.After)
			if !ok {
				break
			}
			if slices.Contains(seen, prev.Number) {
				return refuseSource(at(m), "chaincycle", "mission %d is in a cycle of guest missions (%s); a chain starts after a campaign mission",
					m.Number, cycleText(append(seen, prev.Number)))
			}
			seen = append(seen, prev.Number)
			cur = prev
		}
	}
	return nil
}

// forHeroes names the starting heroes two missions after one win share, ""
// for every hero.
func forHeroes(shared herokind.Set) string {
	if shared == herokind.Every {
		return ""
	}
	return " for " + shared.String()
}

func cycleText(numbers []int) string {
	parts := make([]string, len(numbers))
	for i, n := range numbers {
		parts[i] = fmt.Sprint(n)
	}
	return strings.Join(parts, " after ")
}

// ParseMissions reads data/missions.toml of the mod id: [[mission]] tables
// with the keys kind, key, number, map, texts, title, briefing, after, guest,
// chapter, gold, carry, party, class, sex, passage, map-point and off. A replacing mission takes
// no key of the guest. title and briefing are text keys of the mod read through look;
// "{lang}" in map or texts becomes lang. A refusal names the file and the
// line. The missions kind adds the file form's declarations of the same mod
// after its rows (readMissionMaps). A [[mission-point]] table holds number
// and map-point, one for a mission the file gives no other point.
func ParseMissions(id, file string, data []byte, look func(string) (string, bool), lang string) (MissionData, error) {
	tables, err := rowTables(file, data, "[[mission]]", "[["+missionPointTable+"]]")
	if err != nil {
		return MissionData{}, err
	}
	bad := func(line int, id, format string, args ...any) error {
		return badAt(file, line, id, format, args...)
	}
	var out MissionData
	type afterAt struct {
		line   int
		heroes herokind.Set
	}
	keys, numbers, afters := map[string]int{}, map[int]int{}, map[int][]afterAt{}
	points := map[int]int{}
	for _, t := range tables {
		if t.name == missionPointTable {
			p, err := parseMissionPoint(id, file, t)
			if err != nil {
				return MissionData{}, err
			}
			if first, dup := points[p.Number]; dup {
				return MissionData{}, bad(t.line, "duppoint", "mission %d already has a map-point at line %d", p.Number, first)
			}
			points[p.Number] = t.line
			out.Points = append(out.Points, p)
			continue
		}
		m := Mission{Mod: id, File: file, Line: t.line, Kind: MissionGuest, Carry: CarryJoin, language: lang}
		have := map[string]bool{}
		roadFromLine := 0
		for _, p := range t.pairs {
			have[p.key] = true
			number := func(dst *int, lo, hi int64) error {
				if p.val.kind != tomlInt {
					return bad(p.line, "mustint", "%s must be an integer, not %s", p.key, p.val.kind)
				}
				if p.val.num < lo || p.val.num > hi {
					return bad(p.line, "range", "%s is %d; use %d to %d", p.key, p.val.num, lo, hi)
				}
				*dst = int(p.val.num)
				return nil
			}
			str := func() (string, error) {
				if p.val.kind != tomlString {
					return "", bad(p.line, "muststr", "%s must be a string, not %s", p.key, p.val.kind)
				}
				return p.val.str, nil
			}
			pathIn := func(ref Reference, dst *string) error {
				s, err := str()
				if err != nil {
					return err
				}
				*dst, err = ref.Check(file, p.line, p.key, missionPath(s, lang))
				return err
			}
			text := func(dst, key *string) error {
				k, err := str()
				if err != nil {
					return err
				}
				v, ok := look(k)
				if !ok {
					return bad(p.line, "textkey", "%s names text key %q, which %s and %s do not hold", p.key, k, StringsFile(lang), StringsFile(locale.Other(lang)))
				}
				*dst, *key = v, k
				return nil
			}
			var err error
			switch p.key {
			case "kind":
				if m.Kind, err = str(); err == nil && m.Kind != MissionGuest && !m.Campaign() {
					err = bad(p.line, "choice", "%s is %q; use %s", "kind", m.Kind, strings.Join([]string{MissionGuest, MissionReplace, MissionCampaign}, ", "))
				}
			case "key":
				if m.Key, err = str(); err == nil && !itemKeyPattern.MatchString(m.Key) {
					err = bad(p.line, "badkey", "key %q must be 1 to 32 of a-z, 0-9 and '_', starting with a letter", m.Key)
				}
			case "number":
				err = number(&m.Number, 1, maxMissionNumber)
			case "after":
				m.AfterLine = p.line
				err = number(&m.After, 1, maxMissionNumber)
			case "guest":
				err = number(&m.Guest, 1, maxMissionNumber)
			case "chapter":
				err = number(&m.Chapter, 1, maxMissionNumber)
			case "gold":
				err = number(&m.Gold, 0, maxMissionGold)
			case "AutoGetMission", "Payment":
				if p.key == "AutoGetMission" && p.val.kind == tomlArray {
					m.Links, err = parseAutoLinks(file, p)
					m.AutoLine = p.line
					break
				}
				v, lo, hi := 0, int64(-1), int64(maxMissionNumber)
				if p.key == "Payment" {
					lo, hi = 0, maxMissionGold
				}
				if err = number(&v, lo, hi); err == nil {
					if p.key == "AutoGetMission" {
						m.AutoGetMission, m.AutoLine = &v, p.line
					} else {
						m.Payment = &v
					}
				}
			case "map":
				if err = pathIn(MissionMap, &m.Map); err == nil && strings.Contains(p.val.str, langToken) {
					m.mapTemplate = p.val.str
				}
			case "texts":
				if err = pathIn(MissionTexts, &m.Texts); err == nil && p.val.kind == tomlString {
					m.textsTemplate = p.val.str
				}
			case "report":
				if m.Report, err = str(); err == nil && !ValidDialogueName(m.Report) {
					err = bad(p.line, "reportname", "report %q is no dialogue name: use lower-case letters, digits and '_'", m.Report)
				}
				m.ReportLine = p.line
			case "report-place":
				m.ReportPlaceLine = p.line
				if m.ReportPlace, err = str(); err == nil && !slices.Contains(ReportPlaces, m.ReportPlace) {
					err = bad(p.line, "choice", "%s is %q; use %s", "report-place", m.ReportPlace, strings.Join(ReportPlaces, ", "))
				}
			case "passage":
				if m.Passage, err = str(); err == nil && !slices.Contains(Passages, m.Passage) {
					err = bad(p.line, "choice", "%s is %q; use %s", "passage", m.Passage, strings.Join(Passages, ", "))
				}
			case "briefing-screen":
				if m.BriefingScreen, err = str(); err == nil && !slices.Contains(BriefingScreens, m.BriefingScreen) {
					err = bad(p.line, "choice", "%s is %q; use %s", "briefing-screen", m.BriefingScreen, strings.Join(BriefingScreens, ", "))
				}
			case "road-from":
				if err = number(&m.RoadFrom, 1, maxMissionNumber); err == nil {
					roadFromLine = p.line
				}
			case "route_color":
				if m.RouteColor, err = str(); err == nil {
					if _, ok := RouteColorNamed(m.RouteColor); !ok {
						err = bad(p.line, "choice", "%s is %q; use %s", "route_color", m.RouteColor, strings.Join(RouteColorNames(), ", "))
					}
				}
			case "map-point":
				var mp town.MapPoint
				if mp, err = missionMapPoint(file, p); err == nil {
					m.MapPoint = &mp
				}
			case "title":
				err = text(&m.Title, &m.TitleKey)
			case "briefing":
				err = text(&m.Brief, &m.BriefKey)
			case "carry":
				if m.Carry, err = str(); err == nil && m.Carry != CarryJoin {
					err = bad(p.line, "choice", "%s is %q; use %s", "carry", m.Carry, CarryJoin)
				}
			case "party":
				m.PartyLine = p.line
				if p.val.kind == tomlString && p.val.str == PartyMain {
					m.MainParty = true
				} else if keys, ok := partyKeys(p); ok {
					err = m.setPartyKeys(file, p, keys)
				} else {
					m.Party, err = parseGuestParty(file, p)
				}
			case "class", "sex":
				var word string
				if word, err = str(); err == nil {
					class, sex := m.Class, m.Sex
					if p.key == "class" {
						class = word
					} else {
						sex = word
					}
					if _, perr := herokind.Parse(class, sex); perr != nil {
						err = bad(p.line, "field", "%s: %v", p.key, perr)
					}
					m.Class, m.Sex = class, sex
				}
			case "adjust":
				m.AdjustLine = p.line
				m.Adjust, err = parseAdjust(file, p)
			case OffField:
				if p.val.kind != tomlBool {
					err = bad(p.line, "mustbool", "%s must be true or false, not %s", "off", p.val.kind)
				}
				m.Off, m.OffLine = p.val.flag, p.line
			default:
				err = bad(p.line, "unknownkey", "unknown key %q in [[%s]]", p.key, "mission")
			}
			if err != nil {
				return MissionData{}, err
			}
			if m.RoadLine == 0 && len(m.RoadKeys()) > 0 {
				m.RoadLine = p.line
			}
		}
		if m.Off {
			for _, p := range t.pairs {
				if p.key != OffField && p.key != "number" && p.key != "kind" {
					return MissionData{}, bad(p.line, "missionoffkey", "[[mission]] switches mission %d off and sets %s; an off table holds number and off", m.Number, p.key)
				}
			}
			if !have["number"] {
				return MissionData{}, bad(t.line, "nofield", "[[%s]] has no %s", "mission", "number")
			}
			if first, dup := numbers[m.Number]; dup {
				return MissionData{}, bad(t.line, "dupnumber", "mission number %d is already used at line %d", m.Number, first)
			}
			numbers[m.Number] = t.line
			m.Carry = ""
			out.Missions = append(out.Missions, m)
			continue
		}
		if have["report-place"] && m.Report == "" {
			return MissionData{}, bad(t.line, "needs", "%s needs %s", "report-place", "report")
		}
		if roadFromLine != 0 && m.RoadFrom == m.Number {
			return MissionData{}, bad(roadFromLine, "roadfromself", "road-from is %d, the row's own number", m.RoadFrom)
		}
		if m.Report != "" && !have["map"] {
			return MissionData{}, bad(m.ReportLine, "reportnomap", "report names a dialogue of the mission's map folder; the row names no map")
		}
		if err := m.checkParty(); err != nil {
			return MissionData{}, err
		}
		need := []string{"key", "number", "map", "after"}
		if m.Campaign() {
			need = need[:3]
			if m.Kind == MissionCampaign {
				need = need[:2]
			}
			for _, p := range t.pairs {
				if (p.key == "class" || p.key == "sex") && m.Kind != MissionReplace {
					return MissionData{}, bad(p.line, "replaceguest", "%s belongs to a guest mission or a replacing one; a campaign mission takes no class and no sex of its own, and the mission before it can lead each hero to his own", p.key)
				}
				if m.Heroes() != herokind.Every && !slices.Contains(heroReplaceKeys, p.key) && !(p.key == "party" && p.val.kind == tomlString && p.val.str == PartyMain) {
					return MissionData{}, bad(p.line, "replacehero", "%s cannot go with class or sex; a replacing mission for some starting heroes names only its key, number, map and party = \"main\"", p.key)
				}
				if p.key == "after" {
					return MissionData{}, bad(p.line, "replaceafter", "%s belongs to a guest mission; a replacing mission takes the campaign's", p.key)
				}
			}
			if m.Guest == 0 {
				if have["chapter"] || have["carry"] {
					return MissionData{}, bad(t.line, "chaptercarry", "chapter and carry require guest")
				}
				m.Carry = ""
			}
			if m.MainParty && m.GuestParty() || m.Guest != 0 && len(m.Party) != 0 || have["guest"] && have["party"] {
				return MissionData{}, bad(t.line, "partychoice", "choose party = main, guest with chapter, or a party array")
			}
			if !m.GuestParty() && have["gold"] {
				return MissionData{}, bad(t.line, "goldparty", "gold belongs to a guest mission party")
			}
		} else if have["party"] {
			for _, p := range t.pairs {
				if m.MainParty && (slices.Contains(guestFormOnly, p.key) || p.key == "gold") {
					return MissionData{}, bad(p.line, "mainpartykey", "%s belongs to a guest party; party = main plays the main party with its own purse", p.key)
				}
				if slices.Contains(guestFormOnly, p.key) {
					return MissionData{}, bad(p.line, "partyformkey", "%s belongs to the guest form; a mission with a party names its members in party", p.key)
				}
			}
			m.Carry = ""
		} else if !have["guest"] {
			// A row after a win that names no player plays the main party.
			for _, p := range t.pairs {
				if slices.Contains(guestFormOnly, p.key) || p.key == "gold" {
					return MissionData{}, bad(p.line, "nopartykey", "%s belongs to a guest party; a row without party plays the main party with its own purse", p.key)
				}
			}
			m.MainParty, m.Carry = true, ""
		}
		if !m.Campaign() && (m.SetsLink() || m.Payment != nil) {
			return MissionData{}, bad(t.line, "autoneeds", "AutoGetMission and Payment require kind = campaign or replace")
		}
		for _, k := range need {
			if !have[k] {
				return MissionData{}, bad(t.line, "nofield", "[[%s]] has no %s", "mission", k)
			}
		}
		if first, dup := keys[m.Key]; dup {
			return MissionData{}, bad(t.line, "dupkey", "mission key %q is already used at line %d", m.Key, first)
		}
		keys[m.Key] = t.line
		if first, dup := numbers[m.Number]; dup {
			return MissionData{}, bad(t.line, "dupnumber", "mission number %d is already used at line %d", m.Number, first)
		}
		numbers[m.Number] = t.line
		if m.Campaign() {
			out.Missions = append(out.Missions, m)
			continue
		}
		for _, first := range afters[m.After] {
			if shared := first.heroes & m.Heroes(); shared != 0 {
				return MissionData{}, bad(t.line, "afterdup", "a mission already plays after mission %d%s at line %d", m.After, forHeroes(shared), first.line)
			}
		}
		afters[m.After] = append(afters[m.After], afterAt{t.line, m.Heroes()})
		if m.Number == m.After {
			return MissionData{}, bad(t.line, "afterself", "mission %d cannot play after itself", m.Number)
		}
		out.Missions = append(out.Missions, m)
	}
	for _, m := range out.Missions {
		if line, dup := points[m.Number]; dup && m.MapPoint != nil {
			return MissionData{}, bad(max(line, m.Line), "duppoint", "mission %d already has a map-point at line %d", m.Number, min(line, m.Line))
		}
	}
	return out, nil
}

// parseAutoLinks reads an AutoGetMission list, one { mission, class, sex }
// table a variant, with class and sex read as a guest row's. It refuses two
// variants that admit one hero (two defaults among them) and a list with no
// default that leaves a hero with no variant.
func parseAutoLinks(file string, p tomlPair) ([]AutoLink, error) {
	bad := func(id, format string, args ...any) error {
		return badAt(file, p.line, id, format, args...)
	}
	if len(p.val.list) == 0 {
		return nil, bad("linkempty", "AutoGetMission is an empty list; write a number, -1 or { mission = n } tables")
	}
	var out []AutoLink
	for i, v := range p.val.list {
		shape := bad("linkvariant", "AutoGetMission variant %d must be { mission = n } with class and sex optional", i+1)
		if v.kind != tomlInline {
			return nil, shape
		}
		var l AutoLink
		for _, f := range v.tbl {
			switch {
			case f.key == "mission" && f.val.kind == tomlInt && f.val.num >= 1 && f.val.num <= maxMissionNumber:
				l.Mission = int(f.val.num)
			case (f.key == "class" || f.key == "sex") && f.val.kind == tomlString:
				if f.key == "class" {
					l.Class = f.val.str
				} else {
					l.Sex = f.val.str
				}
				if _, err := herokind.Parse(l.Class, l.Sex); err != nil {
					return nil, bad("linkhero", "AutoGetMission variant %d: %v", i+1, err)
				}
			default:
				return nil, shape
			}
		}
		if l.Mission == 0 {
			return nil, shape
		}
		out = append(out, l)
	}
	sets := linkHeroes(out)
	covered := herokind.Set(0)
	for j, l := range out {
		for i := range j {
			if l.Class == "" && l.Sex == "" && out[i].Class == "" && out[i].Sex == "" {
				return nil, bad("linkshared", "AutoGetMission variants %d and %d both admit %s", i+1, j+1, herokind.Every)
			}
			if shared := sets[i] & sets[j]; shared != 0 {
				return nil, bad("linkshared", "AutoGetMission variants %d and %d both admit %s", i+1, j+1, shared)
			}
		}
		covered |= sets[j]
	}
	if left := herokind.Every &^ covered; left != 0 {
		return nil, bad("linkleft", "AutoGetMission leaves %s with no variant; add one, or one that names neither class nor sex", left)
	}
	return out, nil
}

// heroReplaceKeys are the keys a replacing mission for some starting heroes
// holds: its map is the one thing the hero chooses.
var heroReplaceKeys = []string{"kind", "key", "number", "map", "class", "sex", OffField}

// guestFormOnly are the keys of the guest form a mission with a party does
// not take.
var guestFormOnly = []string{"guest", "chapter", "carry"}

// partyKeys is the character keys of a party written as one string or as a
// list of strings; ok is false for any other shape, which parseGuestParty
// reads or refuses.
func partyKeys(p tomlPair) (keys []string, ok bool) {
	switch p.val.kind {
	case tomlString:
		return []string{p.val.str}, true
	case tomlArray:
		for _, v := range p.val.list {
			if v.kind != tomlString {
				return nil, false
			}
			keys = append(keys, v.str)
		}
		return keys, len(keys) != 0
	}
	return nil, false
}

// setPartyKeys makes the row's party the characters keys name: their plain
// members, as the array of tables names them. The party builder is the
// same one for every form.
func (m *Mission) setPartyKeys(file string, p tomlPair, keys []string) error {
	bad := func(id, format string, args ...any) error {
		return badAt(file, p.line, id, format, args...)
	}
	for i, k := range keys {
		if k == "" {
			return bad("memberempty", "party member %d: character is empty", i+1)
		}
		if k == PartyMain {
			return bad("partywhole", "party member %d: %q is the whole main party and stands alone as party = %[2]q", i+1, k)
		}
		if k == PartyHero {
			m.Party = append(m.Party, GuestMember{Hero: true})
			continue
		}
		m.Party = append(m.Party, GuestMember{Character: k})
	}
	return nil
}

// parseGuestParty reads party, an array of inline tables with the keys
// character or hero, level, weapon, shield, armour, skills and spells.
func parseGuestParty(file string, p tomlPair) ([]GuestMember, error) {
	bad := func(id, format string, args ...any) error {
		return badAt(file, p.line, id, format, args...)
	}
	if p.val.kind != tomlArray {
		return nil, bad("partyarray", "party must be an array of { character = ... } tables, not %s", p.val.kind)
	}
	out := make([]GuestMember, 0, len(p.val.list))
	for i, v := range p.val.list {
		if v.kind != tomlInline {
			return nil, bad("membertable", "party member %d is %s; write { character = \"...\" }", i+1, v.kind)
		}
		var g GuestMember
		has := map[string]bool{}
		for _, f := range v.tbl {
			if has[f.key] && (f.key == "main_class" || f.key == "main_sex") {
				return nil, bad("membertwice", "party member %d sets %s twice", i+1, f.key)
			}
			has[f.key] = true
			str := func() (string, error) {
				if f.val.kind != tomlString {
					return "", bad("membermuststr", "party member %d: %s must be a string, not %s", i+1, f.key, f.val.kind)
				}
				return f.val.str, nil
			}
			var err error
			switch f.key {
			case "main_class", "main_sex", "class", "sex":
				err = readMainHero(file, p.line, f, &g.MainClass, &g.MainSex)
			case "character":
				if g.Character, err = str(); err == nil && g.Character == "" {
					err = bad("memberempty", "party member %d: character is empty", i+1)
				}
			case "level":
				switch {
				case f.val.kind != tomlInt:
					err = bad("memberlevelint", "party member %d: level must be an integer, not %s", i+1, f.val.kind)
				case f.val.num < 1 || f.val.num > MaxGuestLevel:
					err = bad("memberlevel", "party member %d: level is %d; use 1 to %d", i+1, f.val.num, MaxGuestLevel)
				default:
					g.Level = int(f.val.num)
				}
			case "hero":
				if f.val.kind != tomlBool || !f.val.flag {
					err = bad("memberhero", "party member %d: hero must be true; a member that is not the hero names a character", i+1)
				}
				g.Hero = true
			default:
				if gear, gerr := readGear(&g.RowGear, f.key, f.val); gear {
					if gerr != nil {
						err = bad("memberfield", "party member %d: %v", i+1, gerr)
					}
					break
				}
				row, ok := guestRow(f.key)
				if !ok {
					keys := "character, hero, main_class, main_sex, level, " + strings.Join(GearKeys, ", ")
					for _, r := range GuestRows {
						keys += ", " + r.Key
					}
					err = bad("memberunknown", "party member %d: unknown key %q (%s)", i+1, f.key, keys)
					break
				}
				if !row.Valid(f.val) {
					err = bad("memberwant", "party member %d: %s must be %s (%s); leave the key out to keep the member's own", i+1, row.Key, row.Want, row.Hint)
				}
				row.Set(&g, f.val.str)
			}
			if err != nil {
				return nil, err
			}
		}
		if g.Hero {
			for _, key := range append([]string{"character", "level"}, GearKeys...) {
				if has[key] {
					return nil, bad("memberherokey", "party member %d is the hero and takes no %s; the hero comes as he stands", i+1, key)
				}
			}
		} else if !has["character"] {
			return nil, bad("membernochar", "party member %d has no character", i+1)
		}
		out = append(out, g)
	}
	return out, nil
}

func missionPath(p, lang string) string { return strings.ReplaceAll(p, langToken, lang) }

// ReadFiles reads the map and the text files of m from the mod folder dir.
// Every file stays inside the folder; a refusal names the file and the line
// of the declaration.
func (m *Mission) ReadFiles(dir string) error {
	if m.Map != "" {
		b, _, err := MissionMap.ReadIn(dir, m.Map)
		if err != nil {
			return atRow(m.File, m.Line, WithWords(fmt.Errorf("map: %v", err), err))
		}
		m.MapBytes = b
		if m.DialogueFiles, err = m.readDialogues(dir); err != nil {
			return err
		}
		if m.Report != "" {
			if _, err := m.ReportPages(); err != nil {
				return err
			}
		}
	}
	if m.Map == "" && m.Texts == "" {
		return nil
	}
	layer, err := m.ReadPageLayer(PageMod, dir, m.language)
	m.TextFiles, m.OtherLanguageTexts = layer.Files, layer.Other
	if err != nil {
		return atRow(m.File, m.Line, WithWords(fmt.Errorf("texts: %v", err), err))
	}
	if m.Kind == MissionReplace && m.Heroes() != herokind.Every && (len(m.TextFiles) != 0 || len(m.DialogueFiles) != 0) {
		return atRow(m.File, m.Line, refuseWords("replacepages", "map %s carries pages or dialogues; a replacing mission for some starting heroes holds only its map, because the pages of a mission are read by its number for every hero", m.Map))
	}
	return nil
}

// ReportPages are the pages of m's report dialogue in the order the town
// plays them (Dialogue.Pages). A report naming no dialogue file of the map's
// folder is refused by the row's file and line.
func (m Mission) ReportPages() ([]DialogueNode, error) {
	return DialoguePages(MissionPlace{Map: m.Map}.Dialogs(), m.DialogueFiles, PageRef{Key: "report", Name: m.Report, File: m.File, Line: m.ReportLine})
}

// PageRef is a row's key that names a dialogue played as pages, a report
// or a tavern talk: the key, the dialogue's name, and the row's file and
// line.
type PageRef struct {
	Key, Name, File string
	Line            int
}

// DialoguePages are the pages of dialogue ref.Name of folder, whose files
// are files, in the order a town plays them (Dialogue.Pages).
func DialoguePages(folder string, files map[string][]byte, ref PageRef) ([]DialogueNode, error) {
	d, err := NamedDialogue(folder, files, ref)
	if err != nil {
		return nil, err
	}
	return d.Pages()
}

// NamedDialogue is dialogue ref.Name of folder, whose files are files; a name
// the folder does not hold is refused by the row's file and line.
func NamedDialogue(folder string, files map[string][]byte, ref PageRef) (Dialogue, error) {
	b, ok := files[ref.Name]
	if !ok {
		return Dialogue{}, badAt(ref.File, ref.Line, "nodialogue", "%s names dialogue %q, which %s does not hold", ref.Key, ref.Name, folder)
	}
	return ParseDialogue(folder+"/"+ref.Name+".toml", b)
}

// readDialogues reads the dialogue files beside the map, each parsed once so
// a malformed file is refused here, by file and line. A map with no dialogue
// folder has none.
func (m Mission) readDialogues(dir string) (map[string][]byte, error) {
	return readDialogueFolder(dir, MissionPlace{Map: m.Map}.Dialogs(), m.File, m.Line)
}

// ModDialogs is the mod's own dialogue folder, whose dialogues a tavern
// row's talk names.
const ModDialogs = "dialogs"

// DialogueFolder is the one reader of a dialogue folder, a map's or the
// mod's own, for the game and the editor: the files folder of the tree at
// dir holds, a missing folder none, then each of the editor's drafts whose
// path in the mod names a file of folder under, the folder matched as the
// mod tree folds names and nil bytes taking the file out. It parses no
// file: the game's reader refuses one that does not parse
// (parseDialogueFolder), the editor's checks report it. A refusal names
// file and line, the row that reads the folder.
func DialogueFolder(dir, folder string, drafts map[string][]byte, under, file string, line int) (map[string][]byte, error) {
	var files map[string][]byte
	t, err := OpenTree(dir)
	if err != nil {
		return nil, nil
	}
	var entries []fs.DirEntry
	if folder != "" {
		entries, err = t.ReadDir(folder)
	}
	switch {
	case folder == "" || os.IsNotExist(err):
	case err != nil:
		return nil, &ItemFileError{File: file, Line: line, Msg: fmt.Sprintf("dialogues: %v", err)}
	default:
		var names []string
		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
		var readErr error
		files = DialogueFiles(names, MaxFileBytes, func(e string) ([]byte, bool) {
			b, _, err := t.ReadInside(folder + "/" + e)
			if err != nil {
				readErr = atRow(file, line, WithWords(fmt.Errorf("dialogues: %v", err), err))
				return nil, false
			}
			return b, true
		})
		if readErr != nil {
			return nil, readErr
		}
	}
	for rel, b := range drafts {
		at, entry := path.Split(rel)
		if under == "" || namefold.ModTree(at) != namefold.ModTree(under+"/") {
			continue
		}
		for name := range DialogueFiles([]string{entry}, 0, func(string) ([]byte, bool) { return b, true }) {
			switch {
			case b == nil:
				delete(files, name)
			case files == nil:
				files = map[string][]byte{name: b}
			default:
				files[name] = b
			}
		}
	}
	return files, nil
}

// parseDialogueFolder parses each file of folder once, in name order, so a
// malformed file is refused by file and line.
func parseDialogueFolder(folder string, files map[string][]byte) error {
	for _, name := range slices.Sorted(maps.Keys(files)) {
		d, err := ParseDialogue(folder+"/"+name+".toml", files[name])
		if err == nil {
			err = d.checkFolder(folder)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// readDialogueFolder is the game's read of a dialogue folder of the mod at
// dir (DialogueFolder), each file parsed once.
func readDialogueFolder(dir, folder, file string, line int) (map[string][]byte, error) {
	files, err := DialogueFolder(dir, folder, nil, "", file, line)
	if err != nil {
		return nil, err
	}
	return files, parseDialogueFolder(folder, files)
}

// ModTalks is the mod's own dialogue folder of the mod at dir with the
// editor's drafts over it, each file parsed as the game parses it: the
// draft check of a tavern row's talk.
func ModTalks(dir string, drafts map[string][]byte) (map[string][]byte, error) {
	files, err := DialogueFolder(dir, ModDialogs, drafts, ModDialogs, ModDialogs, 0)
	if err != nil {
		return nil, err
	}
	return files, parseDialogueFolder(ModDialogs, files)
}

// ReadTexts reads the pages the map carries in its texts record first, then
// the map's text folders, then its declared mission text folder. A name none
// of lang supplies is read from the other language's pages, the record's
// before the folders'; other names those. With keep, a file whose name it
// does not admit is passed over, whatever the name.
func (m Mission) ReadTexts(dir, lang string, keep ...func(string) bool) (files map[string][]byte, other map[string]bool, err error) {
	lang = m.pageLang(lang)
	if !locale.Known(lang) {
		return nil, nil, fmt.Errorf("unsupported page language %q", lang)
	}
	otherLang := locale.Other(lang)
	inside, held, err := m.mapTexts(dir)
	if err != nil {
		return nil, nil, inFile(m.Map, err)
	}
	record := insidePages{held: held, own: [2]map[string][]byte{{}, {}}, other: map[string][]byte{}}
	for name, b := range inside {
		folder, page := path.Split(name)
		switch folder {
		case lang + "/":
			record.own[0][page] = b
		case "":
			record.own[1][page] = b
		case otherLang + "/":
			record.other[page] = b
		}
	}
	at := m.pageFolders(lang)
	files, other, err = readMissionTexts(dir, at.fallback, at.declared, at.own, at.other, record, keep...)
	if errors.Is(err, os.ErrNotExist) && m.Texts == "" {
		return map[string][]byte{}, nil, nil
	}
	return files, other, err
}

// missionPageFolders are the folders a mission's pages are read from, in
// order: own for the language, other for the other one's.
type missionPageFolders struct {
	own, other         []string
	fallback, declared string
}

func (m Mission) pageFolders(lang string) missionPageFolders {
	otherLang := locale.Other(lang)
	place := MissionPlace{Map: m.Map}
	at := missionPageFolders{own: []string{place.Pages(lang), place.Pages("")}, other: []string{place.Pages(otherLang)}}
	if m.Texts != "" {
		at.declared = path.Clean(missionPath(m.declared(m.Texts, m.textsTemplate), lang))
		at.own = append(at.own, at.declared)
		if tail := path.Base(at.declared); locale.Known(tail) {
			at.fallback = path.Dir(at.declared)
		}
		template := m.textsTemplate
		if template == "" {
			template = m.Texts
		}
		if declaredOther := path.Clean(missionPath(template, otherLang)); declaredOther != at.declared {
			at.other = append(at.other, declaredOther)
		}
	}
	return at
}

// ReadsPageFolder includes pages beside the map and language fallbacks.
func (m Mission) ReadsPageFolder(folder, lang string) bool {
	at := m.pageFolders(lang)
	key := namefold.ModTree(path.Clean(folder))
	matches := func(p string) bool { return p != "" && namefold.ModTree(path.Clean(p)) == key }
	return matches(at.fallback) || slices.ContainsFunc(at.own, matches) || slices.ContainsFunc(at.other, matches)
}

// mapTexts is the page tree the map's texts record holds, keyed as in its
// text folder, and whether the map carries the record: from MapBytes, else
// from the map file in dir. A map that cannot be read or framed carries none.
func (m Mission) mapTexts(dir string) (map[string][]byte, bool, error) {
	b := m.MapBytes
	if b == nil {
		if m.Map == "" {
			return nil, false, nil
		}
		var err error
		if b, _, err = MissionMap.ReadIn(dir, m.Map); err != nil {
			return nil, false, nil
		}
	}
	return alm.TextsOf(b)
}

// insidePages is a map's texts record split for one language: own holds the
// language's pages, then the shared ones; other the other language's.
type insidePages struct {
	held  bool
	own   [2]map[string][]byte
	other map[string][]byte
}

// readMissionTexts reads the record's own pages, folders in order, then the
// parent fallback, then the record's other-language pages and foldersOther
// for the names left. In foldersOther and the record's other-language pages
// a bad path or file name is passed over.
func readMissionTexts(dir, fallback, declared string, folders, foldersOther []string, record insidePages, keep ...func(string) bool) (map[string][]byte, map[string]bool, error) {
	files := map[string][]byte{}
	other := map[string]bool{}
	found := record.held
	passed := func(name string) bool { return len(keep) > 0 && !keep[0](name) }
	take := func(pages map[string][]byte, otherLanguage bool) error {
		for _, name := range slices.Sorted(maps.Keys(pages)) {
			if passed(name) {
				continue
			}
			if !missionTextName.MatchString(name) {
				if otherLanguage {
					continue
				}
				return refuseWords("textname", "the map's texts record holds %s, which is not a mission text file name (a-z, 0-9 and '_', then .txt)", name)
			}
			if _, exists := files[name]; exists {
				continue
			}
			if len(files) >= MaxMissionTexts {
				return refuseWords("textsmax", "at most %d files", MaxMissionTexts)
			}
			files[name] = pages[name]
			if otherLanguage {
				other[name] = true
			}
		}
		return nil
	}
	for _, pages := range record.own {
		if err := take(pages, false); err != nil {
			return nil, nil, err
		}
	}
	t, err := OpenTree(dir)
	if err != nil {
		if record.held {
			err = take(record.other, true)
			return files, other, err
		}
		return nil, nil, err
	}
	if fallback != "" {
		folders = append(folders, fallback)
	}
	read := func(folder string, otherLanguage bool) error {
		if _, err := MissionTexts.Path(folder); err != nil && !(folder == "." && folder == fallback) {
			// A folder derived from the map's name is one byte longer than
			// the name, so the rule can refuse it for a name it admits. No
			// mod holds such a folder: only the declared one keeps the rule.
			if otherLanguage || folder != declared && folder != fallback {
				return nil
			}
			return refuseWords("textspath", "texts %q is not a path inside its folder", folder)
		}
		entries, err := t.ReadDir(folder)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		readEntry := t.ReadListed(folder)
		for _, e := range entries {
			if e.IsDir() || passed(e.Name()) {
				continue
			}
			if !missionTextName.MatchString(e.Name()) {
				if folder == fallback || otherLanguage {
					continue
				}
				return refuseWords("textname", "%s is not a mission text file name (a-z, 0-9 and '_', then .txt)", filepath.Join(dir, filepath.FromSlash(folder), e.Name()))
			}
			if _, exists := files[e.Name()]; exists {
				continue
			}
			if len(files) >= MaxMissionTexts {
				return refuseWords("textsmax", "at most %d files", MaxMissionTexts)
			}
			b, _, err := readEntry(e)
			if err != nil {
				return err
			}
			files[e.Name()] = b
			if otherLanguage {
				other[e.Name()] = true
			}
		}
		return nil
	}
	for _, folder := range folders {
		if err := read(folder, false); err != nil {
			return nil, nil, err
		}
	}
	if err := take(record.other, true); err != nil {
		return nil, nil, err
	}
	for _, folder := range foldersOther {
		if err := read(folder, true); err != nil {
			return nil, nil, err
		}
	}
	if !found {
		folder := filepath.Join(dir, filepath.FromSlash(folders[len(folders)-1]))
		return nil, nil, Refuse(whyID("nofolder"), fmt.Errorf("no such folder %s: %w", folder, os.ErrNotExist), folder)
	}
	return files, other, nil
}

// HeroReplacing reports that a replacing mission of mission n plays for only
// some starting heroes: its map is then served at HeroMapAddress.
func (d MissionData) HeroReplacing(n int) (Mission, bool) {
	if m, ok := d.Replacing(n); ok && m.Heroes() != herokind.Every {
		return m, true
	}
	return Mission{}, false
}

// HeroMapAddress is the address a replacing mission for some heroes serves
// its map at, beside the install's map at address that the other heroes play.
func HeroMapAddress(address string) string {
	return strings.TrimSuffix(address, ".alm") + ".hero.alm"
}

func (m Mission) checkParty() error {
	if m.Party == nil {
		return nil
	}
	for _, k := range herokind.PictureOrder {
		if !m.Heroes().Holds(k) {
			continue
		}
		party := m.ForHero(k).Party
		if len(party) == 0 || len(party) > MaxGuestParty {
			return badAt(m.File, m.PartyLine, "partysize", "party has %d members, expected 1 to %d for %s", len(party), MaxGuestParty, k.String())
		}
		for i, g := range party {
			if slices.ContainsFunc(party[:i], func(o GuestMember) bool { return o.ID() == g.ID() && o.Hero == g.Hero }) {
				if g.Hero {
					return badAt(m.File, m.PartyLine, "partyherotwice", "party names the hero twice for %s", k.String())
				}
				return badAt(m.File, m.PartyLine, "partychartwice", "party names character %q twice for %s", g.Character, k.String())
			}
		}
	}
	return nil
}

func (d MissionData) ForHero(k herokind.Kind) MissionData {
	d.Missions = slices.Clone(d.Missions)
	for i, m := range d.Missions {
		d.Missions[i] = m.ForHero(k)
	}
	return d
}
