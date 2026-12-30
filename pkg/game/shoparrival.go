package game

import (
	"againrom/pkg/random"
	"againrom/pkg/secondshop"
)

// shopOccasion is how a town was arrived at; it decides what the arrival's
// stock is drawn from.
type shopOccasion uint8

const (
	// arrivedFromMap is the homecoming at the end of a mission.
	arrivedFromMap shopOccasion = iota
	// arrivedFromWorldMap is the travel's end at a town.
	arrivedFromWorldMap
	// arrivedByLoad is a LOAD in a town.
	arrivedByLoad
)

// shopDraw is the randomness one town arrival draws its stock from: the shop
// stock stream the occasion shares, or, when own is set, the seed it holds.
type shopDraw struct {
	stream *random.Stream
	seed   int64
	own    bool
}

// newShopDraw is the one place the occasion picks the randomness: a LOAD draws
// newly drawn goods from a fresh seed of the service, every other occasion
// draws on the stream it is handed.
func newShopDraw(o shopOccasion, svc *random.Service, stream func() *random.Stream) shopDraw {
	if o == arrivedByLoad {
		return shopDraw{seed: svc.FreshSeed(random.ShopStock), own: true}
	}
	return shopDraw{stream: stream()}
}

// seededShopDraw is the draw of a session Shop's timed refill: the seed it is
// handed, with no shared stream.
func seededShopDraw(seed int64) shopDraw { return shopDraw{seed: seed, own: true} }

// shopDraw is the randomness a town arrival on occasion o draws its stock from
// on the shared stock stream of the random service.
func (f *FrontEnd) shopDraw(o shopOccasion) shopDraw {
	svc := f.randomService()
	return newShopDraw(o, svc, func() *random.Stream { return svc.Stream(random.ShopStock) })
}

// seeded is the seed and shared stream a campaign-seeded draw takes: the held
// seed with no stream, or the campaign's own seed, after a LOAD with its fresh
// seed folded in, and the stream.
func (d shopDraw) seeded(campaign int64) (int64, *random.Stream) {
	if d.own {
		return d.seed, nil
	}
	return d.stream.Reloaded(campaign), d.stream
}

// raw is the raw draw a record-filled stock reads.
func (d shopDraw) raw() secondshop.Rand {
	if d.own {
		return random.NewGo(d.seed).Raw
	}
	return d.stream.Raw
}
