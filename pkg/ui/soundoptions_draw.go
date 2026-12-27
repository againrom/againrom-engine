package ui

import (
	"fmt"
	"image"

	"againrom/pkg/audio"
	"againrom/pkg/render/text"
)

// soundTrackRows is how many track titles the list shows at once.
const soundTrackRows = 4

// soundTrackBox is the track list: the shared list at the list box's
// argument rectangle, with its bar at the right edge (MENU-121).
func soundTrackBox(f *text.Font) listBox {
	return newListBox(soundOptionsDialog.Rect(40, 80, soundOptionsDialog.W()-64, 170), soundTrackRows, f).framed()
}

func soundChannelBounds(channel audio.Channel) image.Rectangle {
	g := soundOptionsDialog
	span := [...][2]int{{175, 214}, {224, 264}, {275, 314}}[channel]
	return g.Rect(258, span[0], g.W()-40, span[1])
}

func soundPlaybackButtons() (image.Rectangle, image.Rectangle, image.Rectangle) {
	g := soundOptionsDialog
	return g.Rect(40, 256, 140, 280), g.Rect(150, 256, 252, 280), g.Rect(40, 290, 252, 314)
}

func soundMasterButtons() (image.Rectangle, image.Rectangle) {
	g := soundOptionsDialog
	return g.Rect(184, 318, 208, 336), g.Rect(252, 318, 276, 336)
}

func soundSliderRect(channel audio.Channel) image.Rectangle {
	r := soundChannelBounds(channel)
	return image.Rect(r.Min.X, r.Max.Y-widgetSpriteSize, r.Max.X, r.Max.Y)
}

func soundTrackBar(f *text.Font) vScrollBar { return vScrollBar{Rect: soundTrackBox(f).Bar()} }

// soundOptionsPage is the Sound Options page; the page's message wraps
// under the title.
func soundOptionsPage(f *flow) settingsPage {
	if f.soundOptions.Read == nil {
		return settingsPage{}
	}
	g := soundOptionsDialog
	return settingsPage{dialog: g, titleSpan: g.W(), title: f.soundOptions.Words.Title,
		control: (*App).soundOptionsControl, extras: (*App).soundOptionsExtras, enterOK: true,
		notice: image.Rect(g.Min.X+40, g.Min.Y+44, g.Max.X-40, g.Min.Y+80)}
}

// soundOptionsControl is a Sound Options row's control: each channel a
// slider over positions 0..soundSliderRange (MENU-118), the tracks the
// shared list (MENU-120), two checkboxes and the push buttons.
func (a *App) soundOptionsControl(row gameMenuRow, c *settingsControl) {
	f := a.flow
	if channel, ok := soundActionChannel(row.Action); ok {
		c.kind, c.label, c.focusing = settingsSlider, f.soundOptions.Words.Labels[channel], true
		c.slider = hSlider{Rect: soundSliderRect(channel), Pos: soundPercentSlider(f.soundOptions.Read()[channel]), Max: soundSliderRange}
		c.set = func(pos int) int { f.applySoundSlider(channel, soundSliderPercent(pos)); return pos }
		c.released = func() {
			if channel == audio.EffectsChannel {
				a.playUISound(UISoundOptionsTest)
			} else if channel == audio.SpeechChannel {
				a.playSpeechTest()
			}
		}
		if row.Enabled {
			c.adjust = func(delta int) { f.stepSoundSlider(channel, delta*soundKeyStep) }
		}
		return
	}
	switch {
	case row.Action == gameMenuMusicTracks:
		list := f.soundOptions.list
		c.kind, c.label, c.list, c.box = settingsList, f.soundOptions.Words.Tracks, list, soundTrackBox(f.menuFont)
		c.labelAt = image.Pt(c.rect.Min.X, soundOptionsDialog.Min.Y+60)
		c.text = func(row, _ int) string { return list.Rows()[row].Text }
	case isSoundCheck(row.Action):
		c.kind, c.on = settingsCheck, f.soundOptions.acknowledgments
		if row.Action == gameMenuMusicRandom {
			c.on = f.soundOptions.ReadPlayback().RandomOrder
		}
	case row.Action == gameMenuVolumeDown:
		c.label, c.literal = "-", true
	case row.Action == gameMenuVolumeUp:
		c.label, c.literal = "+", true
	}
}

// soundOptionsExtras is the master volume between its two buttons.
func (a *App) soundOptionsExtras() []settingsControl {
	_, master, _ := a.flow.readMenuSound()
	down, up := soundMasterButtons()
	return []settingsControl{{kind: settingsText, rect: image.Rect(down.Max.X, down.Min.Y, up.Min.X, down.Max.Y), label: fmt.Sprintf("%d%%", master)}}
}
