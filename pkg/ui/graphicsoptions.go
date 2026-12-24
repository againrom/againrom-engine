package ui

import "againrom/pkg/render/terrain"

// GraphicsOptions are presentation preferences. The zero value preserves the
// previous renderer. They never enter the simulation or imported SAV carriers.
type GraphicsOptions struct {
	Smoothing, HideShadows, DisableLighting, StaticObjects bool
	// HideLootDots switches off the minimap's ground-sack marks. The zero
	// value shows them. It is presentation only and never enters the World.
	HideLootDots bool
	// HideNames switches off the labels over units; the zero value shows them
	// (R2-ENGINE-1180, R2-ENGINE-5829).
	HideNames bool
	// PlayerColourLines draws message lines in the alternative colours.
	PlayerColourLines bool
}

func (v *Viewer) SetGraphicsOptions(options GraphicsOptions) {
	if options.StaticObjects {
		options.DisableLighting = true // TOWN-OPTIONS-457's commit coupling.
	}
	if v.graphics.PlayerColourLines != options.PlayerColourLines {
		v.messages.serial++
	}
	v.graphics = options
}

func (v *Viewer) GraphicsOptions() GraphicsOptions { return v.graphics }

func (v *Viewer) SetSackBoundaries(frames []*terrain.StaticFrame) {
	v.sackBoundaries = make(map[*terrain.StaticFrame]*terrain.StaticFrame)
	for i, boundary := range frames {
		if i < len(v.sackFrames) && boundary != nil && v.sackFrames[i] != nil {
			v.sackBoundaries[v.sackFrames[i]] = boundary
		}
	}
}
