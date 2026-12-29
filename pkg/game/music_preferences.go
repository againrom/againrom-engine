package game

import (
	"strings"

	"againrom/pkg/ui"
)

func (s OptionsStore) MusicPreferences() (p ui.MusicPreferences, err error) {
	p = ui.DefaultMusicPreferences()
	if p.Enabled, err = s.readSwitch("MusicEnabled", p.Enabled); err != nil {
		return p, err
	}
	p.RandomOrder, err = s.readSwitch("RandomOrder", p.RandomOrder)
	return p, err
}

func (s OptionsStore) SetMusicPreferences(p ui.MusicPreferences) error {
	return s.setInts(switchAt("MusicEnabled", p.Enabled), switchAt("RandomOrder", p.RandomOrder))
}

func musicTitles(table *TextTable) map[string]string {
	titles := map[string]string{}
	for i := 0; i < table.Lines(); i++ {
		line, _ := table.At(i)
		key, value, found := strings.Cut(line, "=")
		if found && key != "" && value != "" {
			titles[strings.ToLower(key)] = value
		}
	}
	return titles
}

func (f *FrontEnd) wireMusicPreferences(c *ui.SoundOptionControls) {
	p, _ := f.Options.MusicPreferences()
	c.ReadPlayback = func() ui.MusicPreferences { return p }
	c.WritePlayback = func(next ui.MusicPreferences) error {
		if f.Options.Path != "" {
			if err := f.Options.fromKey().SetMusicPreferences(next); err != nil {
				return err
			}
		}
		p = next
		return nil
	}
	var table *TextTable
	if f.Archives != nil {
		table = LoadTextTable(f.Archives.Containers, mainPrefix+"text/tunes.txt", f.textCode())
	}
	titles := musicTitles(table)
	c.TrackTitle = func(name string) string {
		if title := titles[strings.ToLower(name)]; title != "" {
			return title
		}
		return name
	}
}
