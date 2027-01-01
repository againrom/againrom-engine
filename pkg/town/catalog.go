package town

import (
	"fmt"
	"image"
	"slices"

	"againrom/pkg/strictjson"
)

// Catalog is the list of towns a game offers, as data. Each game fills one
// from its own file; a later source may supply entries in the same format.
// The composer reads no entry itself: the campaign resolves each name an
// entry carries against its own tables.
type Catalog struct {
	Catalog string   `json:"catalog"`
	Cite    []string `json:"cite"`
	Towns   []Entry  `json:"towns"`
	// OfferTable names the shape and key of Offers.
	OfferTable OfferTable `json:"offer-table,omitempty"`
	// Offers are the option rows of the towns' taverns or inns, in offer
	// order. Nil states none: each tavern then reads its chapter's own
	// offer data.
	Offers []OfferRow `json:"offers,omitempty"`
	// Mercenaries is the rule the towns' taverns build their mercenary
	// roster and price their squads by; nil for towns with none.
	Mercenaries *MercenaryRule `json:"mercenaries,omitempty"`
	// HeroSlots are the bank slots the hero of an inn row's hero condition
	// is read in; nil for a catalog whose rows state none.
	HeroSlots *HeroSlots `json:"hero-slots,omitempty"`
}

// maxTavernValue bounds an NPC record and a mission: a save holds each in
// 16 bits.
const maxTavernValue = 1<<16 - 1

// Entry is one town of a catalog. Every field is plain data: the hook set,
// the offer source and the map point are names the campaign resolves, never
// code.
type Entry struct {
	Key string `json:"key,omitempty"`
	// ID is the town's identifier, unique within the catalog and positive;
	// it is the key of the town's state and of the place "town ID".
	ID int `json:"id"`
	// Description is the name of the town description the town screen is
	// composed from.
	Description string `json:"description"`
	// Hooks names the campaign hook set the description's hooks, conditions
	// and values resolve in.
	Hooks string `json:"hooks"`
	// Offers names where the town's tavern, shop and school offers come from.
	Offers string `json:"offers"`
	// MapPoint is where the town stands on the world map.
	MapPoint MapPoint `json:"map-point"`
	// Name is the town's title on the world map's travel card; empty draws
	// the map's own town word.
	Name string `json:"name,omitempty"`
	// NameKey is the mod text key the title is read from in the play
	// language; empty reads Name alone.
	NameKey string `json:"name-key,omitempty"`
	// Brief is the town's description text on the world map; BriefKey is the
	// mod text key it is read from in the play language.
	Brief    string `json:"brief,omitempty"`
	BriefKey string `json:"brief-key,omitempty"`
	// Picture names the town's picture, a PNG of the mod that declared it
	// (the mod's ID and the path inside it once loaded).
	Picture string `json:"picture,omitempty"`
	// OpensAfter is the mission whose win opens the town to travel; zero
	// opens it from the start.
	OpensAfter int `json:"opens-after,omitempty"`
	// Missions are the missions the town's buildings offer. An empty list
	// offers every mission no other entry lists.
	Missions []int    `json:"missions,omitempty"`
	Cite     []string `json:"cite"`
	// Stock is the town of the game whose assortment the shop of a mod's town
	// in the second game draws, 0 for none; nil states none (StockTown).
	Stock *int `json:"-"`
	// ClosesAfter is the mission whose win takes a town of the second game off
	// the world map, zero for none. Closed takes it off from the start.
	ClosesAfter int  `json:"-"`
	Closed      bool `json:"-"`
}

// Closes reports that the town is closed or closes in the campaign.
func (e Entry) Closes() bool { return e.Closed || e.ClosesAfter != 0 }

const (
	// DefaultStock is the town a mod's town without a stock draws by.
	DefaultStock = 2
	// LastStock is the highest town a stock names.
	LastStock = 3
)

// StockTown is the town whose assortment the shop of a mod's town draws, 0 for
// none.
func (e Entry) StockTown() int {
	if e.Stock == nil {
		return DefaultStock
	}
	return *e.Stock
}

// MapPoint says where a town's world-map point is read from: exactly one of
// Object, Record and Point is set.
type MapPoint struct {
	// Object is the number of the world-map registry object whose point the
	// town stands at, counted from 1.
	Object int `json:"object,omitempty"`
	// Record is true when the point is the world-map description's catalog
	// record of this town: the record of the town kind and the town's ID.
	Record bool `json:"record,omitempty"`
	// Point and Rect state the point as a registry object states it: the
	// route point [x, y] and the clickable rectangle [x, y, width, height],
	// in map pixels. Rect is given with Point and only with it.
	Point []int `json:"point,omitempty"`
	Rect  []int `json:"rect,omitempty"`
}

// sources counts the point sources the map point names.
func (p MapPoint) sources() int {
	n := 0
	for _, set := range []bool{p.Object != 0, p.Record, p.Point != nil} {
		if set {
			n++
		}
	}
	return n
}

// Check is the map point's own rule, a town's or a mission row's: exactly
// one source, a positive object, and a stated point of two coordinates with
// a rectangle of four, none negative and the rectangle not empty.
func (p MapPoint) Check() error {
	switch {
	case p.sources() != 1, p.Object < 0:
		return fmt.Errorf("must name exactly one map point source")
	case p.Point == nil && p.Rect != nil:
		return fmt.Errorf("states a map rect without a point")
	case p.Point == nil:
		return nil
	case len(p.Point) != 2 || p.Point[0] < 0 || p.Point[1] < 0:
		return fmt.Errorf("map point %v is not [x, y] of two coordinates from 0", p.Point)
	case len(p.Rect) != 4 || p.Rect[0] < 0 || p.Rect[1] < 0 || p.Rect[2] <= 0 || p.Rect[3] <= 0:
		return fmt.Errorf("map rect %v is not [x, y, width, height] with coordinates from 0 and a positive size", p.Rect)
	}
	return nil
}

// Stated answers a stated point and its rectangle; false for a point read
// from the install.
func (p MapPoint) Stated() (point image.Point, rect image.Rectangle, ok bool) {
	if len(p.Point) != 2 || len(p.Rect) != 4 {
		return image.Point{}, image.Rectangle{}, false
	}
	return image.Pt(p.Point[0], p.Point[1]), image.Rect(p.Rect[0], p.Rect[1], p.Rect[0]+p.Rect[2], p.Rect[1]+p.Rect[3]), true
}

// MovedTo is the stated point at at, the one form an edit writes a town's
// or a mission row's point in: the click rectangle keeps the size p states
// and stands centred on at; a point read from the install has no size and
// takes size.
func (p MapPoint) MovedTo(at, size image.Point) MapPoint {
	_, r, ok := p.Stated()
	if !ok {
		r = image.Rectangle{Max: size}
	}
	wd, ht := r.Dx(), r.Dy()
	return MapPoint{Point: []int{at.X, at.Y}, Rect: []int{max(0, at.X-wd/2), max(0, at.Y-ht/2), wd, ht}}
}

// EntryError is a refusal of one town's entry: Town names the town.
type EntryError struct {
	Town int
	Err  error
}

func (e *EntryError) Error() string { return e.Err.Error() }
func (e *EntryError) Unwrap() error { return e.Err }

// EntryErrorf is a refusal of town id's entry.
func EntryErrorf(id int, format string, args ...any) error {
	return &EntryError{Town: id, Err: fmt.Errorf(format, args...)}
}

// CatalogVocabulary is the hook set and offer source names a campaign
// answers.
type CatalogVocabulary struct {
	HookSets     []string
	OfferSources []string
}

// DecodeCatalog reads a catalog strictly: an unknown field, data after the
// catalog, a hook set or offer source outside vocab, or an entry that fails
// Validate is a named error.
func DecodeCatalog(data []byte, vocab CatalogVocabulary) (*Catalog, error) {
	c, rest, err := strictjson.Decode[Catalog](data, "town catalog", strictjson.Rest)
	if err != nil {
		return nil, err
	}
	if rest != nil {
		return nil, fmt.Errorf("town catalog %s: trailing data %q", c.Catalog, firstBytes(rest))
	}
	if err := c.Check(vocab); err != nil {
		return nil, err
	}
	return c, nil
}

// Check is the decode's rules over a catalog built in memory: Validate, and
// every hook set and offer source inside vocab.
func (c *Catalog) Check(vocab CatalogVocabulary) error {
	if err := c.Validate(); err != nil {
		return err
	}
	for _, e := range c.Towns {
		if !slices.Contains(vocab.HookSets, e.Hooks) {
			return EntryErrorf(e.ID, "town catalog %s: town %d names hook set %q the campaign does not answer", c.Catalog, e.ID, e.Hooks)
		}
		if !slices.Contains(vocab.OfferSources, e.Offers) {
			return EntryErrorf(e.ID, "town catalog %s: town %d names offer source %q the campaign does not answer", c.Catalog, e.ID, e.Offers)
		}
	}
	return nil
}

// Validate checks the catalog's own rules: a name, at least one town, and
// for each town a positive unique ID, a description, a hook set, an offer
// source, exactly one well-formed map point source, no negative opening
// mission and positive missions no other town lists. A refusal of one entry
// is an EntryError.
func (c *Catalog) Validate() error {
	if c.Catalog == "" {
		return fmt.Errorf("town catalog: no name")
	}
	if len(c.Towns) == 0 {
		return fmt.Errorf("town catalog %s: no town", c.Catalog)
	}
	seen := map[int]bool{}
	listed := map[int]int{}
	for _, e := range c.Towns {
		bad := func(format string, args ...any) error { return EntryErrorf(e.ID, format, args...) }
		switch {
		case e.ID <= 0:
			return bad("town catalog %s: town ID %d is not positive", c.Catalog, e.ID)
		case seen[e.ID]:
			return bad("town catalog %s: town ID %d repeats", c.Catalog, e.ID)
		case e.Description == "":
			return bad("town catalog %s: town %d names no description", c.Catalog, e.ID)
		case e.Hooks == "":
			return bad("town catalog %s: town %d names no hook set", c.Catalog, e.ID)
		case e.Offers == "":
			return bad("town catalog %s: town %d names no offer source", c.Catalog, e.ID)
		case e.OpensAfter < 0:
			return bad("town catalog %s: town %d opens after mission %d", c.Catalog, e.ID, e.OpensAfter)
		}
		if err := e.MapPoint.Check(); err != nil {
			return bad("town catalog %s: town %d %v", c.Catalog, e.ID, err)
		}
		for _, m := range e.Missions {
			if m <= 0 {
				return bad("town catalog %s: town %d offers mission %d", c.Catalog, e.ID, m)
			}
			if other, ok := listed[m]; ok {
				return bad("town catalog %s: mission %d is listed by towns %d and %d", c.Catalog, m, other, e.ID)
			}
			listed[m] = e.ID
		}
		seen[e.ID] = true
	}
	if h := c.HeroSlots; h != nil && (h.Mage < 0 || h.Female < 0 || h.Mage == h.Female) {
		return fmt.Errorf("town catalog %s: hero-slots %+v are negative or one slot", c.Catalog, *h)
	}
	if err := c.validateOffers(seen); err != nil {
		return err
	}
	return c.Mercenaries.validate(c.Catalog)
}

// Town answers the entry of town id.
func (c *Catalog) Town(id int) (Entry, bool) {
	if c == nil {
		return Entry{}, false
	}
	for _, e := range c.Towns {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// All are the entries of the catalog, none of a nil one.
func (c *Catalog) All() []Entry {
	if c == nil {
		return nil
	}
	return c.Towns
}

// IDs answers the catalog's town IDs in catalog order.
func (c *Catalog) IDs() []int {
	if c == nil {
		return nil
	}
	ids := make([]int, 0, len(c.Towns))
	for _, e := range c.Towns {
		ids = append(ids, e.ID)
	}
	return ids
}
