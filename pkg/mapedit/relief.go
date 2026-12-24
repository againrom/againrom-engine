package mapedit

import "againrom/pkg/formats/alm"

// Relief is the settings of the random heights: one hill or hollow per Cells
// cells, a radius of SizeFrom..SizeTo cells and a change of
// HeightFrom..HeightTo, Hollows per cent of them down. Step gives a hill the
// whole change over its circle instead of the cosine fall-off. FromEven lays
// the hills over the height Even instead of the present ones. The result
// inside the edge ring stays within Low..High. The zero value stands for
// DefaultRelief. Noise is a relief of its own and reads no other setting: the
// original new map's step of -6..6 on every height of 7..120 (R2-ASSET-470).
type Relief struct {
	Cells                int
	SizeFrom, SizeTo     int
	HeightFrom, HeightTo int
	Hollows              int
	Step, FromEven       bool
	Even, Low, High      int
	Noise                bool
	Jitter               bool
}

// DefaultRelief is the settings a random relief starts from.
func DefaultRelief() Relief {
	return Relief{Cells: 64, SizeFrom: 3, SizeTo: 8, HeightFrom: 8, HeightTo: 32, Hollows: 50, Even: 64, High: alm.MaxHeight}
}

// reliefMinCells bounds the number of hills, and with it the time one relief
// takes, at one hill per two cells by two.
const reliefMinCells = 4

// ReliefError is a setting outside Min..Max, or, when Above is set, a
// setting Field above the setting Above. Fields are named by their keys:
// cells, sizefrom, sizeto, heightfrom, heightto, hollows, even, low, high.
type ReliefError struct {
	Field, Above string
	Min, Max     int
}

func (e *ReliefError) Error() string {
	if e.Above != "" {
		return "mapedit: relief " + e.Field + " is above " + e.Above
	}
	return "mapedit: relief " + e.Field + " is out of range"
}

// Check refuses a setting outside what the height brush and the format take,
// and a lower bound above its upper one.
func (r Relief) Check() error {
	if r.Noise || r.Jitter {
		return nil
	}
	for _, f := range []struct {
		key         string
		v, min, max int
	}{
		{"cells", r.Cells, reliefMinCells, alm.MaxSide * alm.MaxSide},
		{"sizefrom", r.SizeFrom, 0, MaxRadius},
		{"sizeto", r.SizeTo, 0, MaxRadius},
		{"heightfrom", r.HeightFrom, 1, alm.MaxHeight},
		{"heightto", r.HeightTo, 1, alm.MaxHeight},
		{"hollows", r.Hollows, 0, 100},
		{"even", r.Even, 0, alm.MaxHeight},
		{"low", r.Low, 0, alm.MaxHeight},
		{"high", r.High, 0, alm.MaxHeight},
	} {
		if f.v < f.min || f.v > f.max {
			return &ReliefError{Field: f.key, Min: f.min, Max: f.max}
		}
	}
	switch {
	case r.SizeFrom > r.SizeTo:
		return &ReliefError{Field: "sizefrom", Above: "sizeto"}
	case r.HeightFrom > r.HeightTo:
		return &ReliefError{Field: "heightfrom", Above: "heightto"}
	case r.Low > r.High:
		return &ReliefError{Field: "low", Above: "high"}
	}
	return nil
}

// hollowOdds is per cent p as the smallest draw: draw(n) < k is a hollow.
// Half comes out as one draw of two.
func hollowOdds(p int) (k, n int) {
	a, b := p, 100
	for a != 0 {
		a, b = b%a, a
	}
	return p / b, 100 / b
}
