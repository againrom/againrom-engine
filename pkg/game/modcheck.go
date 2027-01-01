package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"againrom/pkg/base"
	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// ModCheckLines is the report of the mods a run loaded: one line for the
// set, one per mod in load order with its settings, the rules the mods set,
// a summary per data kind they hold and the install files they serve.
// againrom -check prints each line after "againrom: " and the map editor's
// overview of a mod shows them.
func ModCheckLines(res modrt.Result) []string {
	lines := []string{fmt.Sprintf("%d mod(s) active on %s, mod-set %s", len(res.Ordered), res.Set.Base, res.Set.Digest())}
	for i, m := range res.Ordered {
		entry := res.Set.Mods[i]
		var settings []string
		for _, v := range entry.Settings {
			settings = append(settings, v.Key+"="+v.Value.String())
		}
		lines = append(lines, fmt.Sprintf("mod %d: %s %s %q applies-to=%s settings=%s dir=%s", i+1,
			m.Manifest.ID, m.Manifest.Version, m.Manifest.Title, strings.Join(m.Manifest.AppliesTo, ","),
			strings.Join(settings, ","), m.Dir))
	}
	lines = append(lines, fmt.Sprintf("rules skill_cap=%d", res.Rules.SkillCap()))
	for _, p := range res.Providers {
		lines = append(lines, "rule "+p)
	}
	for _, k := range mod.DataKinds() {
		if line := k.Summary(res.Data); line != "" {
			lines = append(lines, line)
		}
	}
	if !res.Files.Empty() {
		var free []string
		for _, m := range res.Set.Mods {
			if m.StateFree {
				free = append(free, m.ID)
			}
		}
		lines = append(lines, fmt.Sprintf("install files=%d state-free=%s (a mod with no rule, no data file and no text file; the others are in a save's mod mark)", len(res.Files.Files), strings.Join(free, ",")))
	}
	for _, w := range res.Warnings {
		lines = append(lines, "warning: "+w)
	}
	lines = append(lines, unpricedShelf(res.Data.Items)...)
	profile, _ := base.Find(res.Set.Base)
	bank := townBookOf(profile).hasBank()
	words := map[int]string{}
	for _, r := range res.Towns.Records {
		if r.Off && !bank {
			delete(words, r.Entry.ID)
		} else if r.Entry.Key != "" {
			words[r.Entry.ID] = r.Entry.Key
		}
	}
	keys := map[string]bool{}
	for _, word := range words {
		keys[word] = true
	}
	for _, e := range res.Views {
		if e.Place == "town" && e.At == nil {
			lines = append(lines, fmt.Sprintf("warning: %s/%s: at 640x480, 800x600 and 1024x768 only Alt+M opens this town entry. Use at= to place a button.", e.Mod, e.Source))
		}
		if e.Town != "" && !keys[e.Town] && !shippedTownKey(e.Town) {
			lines = append(lines, fmt.Sprintf("warning: %s/%s: unknown town %q", e.Mod, e.Source, e.Town))
		}
	}
	return lines
}

func (f *FrontEnd) checkPageApp(views []modui.Entry) (*ui.App, error) {
	a := ui.NewApp("", nil, nil, nil)
	f.setAppWords(a, f.textSelector())
	a.SetTown(f.TownScreen())
	return a, a.SetModScreens(nil, views...)
}

func (f *FrontEnd) checkPageItems(run modrt.Result) ([]string, error) {
	words := mapload.NewScriptWords(f.Table)
	var drawn func(string) bool
	if f.Archives != nil {
		shop := &shopController{in: &f.InstallResources}
		drawn = func(word string) bool {
			item, _ := mapload.ItemByWord(word, f.Table)
			return shop.shopItemIcon(item) != nil
		}
	}
	issues, warnings := run.CheckPageItems(words, func(field, word string) bool {
		switch field {
		case "item":
			_, ok := mapload.ItemByWord(word, f.Table)
			return ok
		case "item kind":
			return mapload.KnownItemKind(word)
		case "spell":
			return slices.Contains(rules.SpellCatalog(), word)
		case "cast_spell":
			return f.hasSpell(word)
		default:
			return mapload.KnownUnitWord(f.Table, field, word)
		}
	}, func(name rules.UnitName) error {
		_, err := words.Creature(name)
		return err
	}, drawn)
	warnings = append(warnings, f.closedHires(run.MaySetHire)...)
	if len(issues) > 0 {
		return warnings, errors.New(strings.Join(issues, "\n"))
	}
	return warnings, nil
}

// hasSpell reports a spell of this game or one a mod brings into it.
func (f *FrontEnd) hasSpell(word string) bool {
	game := mapload.SpellGameOf(f.Table)
	if _, ok := rules.SpellNumber(game, word); ok {
		return true
	}
	id, ok := rules.BroughtSpellNumber(game, word)
	return ok && sim.BroughtSpells(game, mapload.SpellRules(f.Table))&(1<<id) != 0
}

func (f *FrontEnd) CheckModPages(run modrt.Result) ([]string, error) {
	warnings, err := f.checkPageItems(run)
	if err != nil {
		return warnings, err
	}
	views := run.Views
	for _, e := range views {
		if e.At != nil {
			a, err := f.checkPageApp(views)
			if err != nil {
				return warnings, err
			}
			return append(warnings, a.ModEntryWarnings()...), nil
		}
	}
	return warnings, nil
}

func unpricedShelf(d mod.ItemData) []string {
	last := map[string]mod.ItemRow{}
	for _, r := range d.Rows {
		last[r.Key] = r
	}
	for _, c := range d.Changes {
		if c.Off != nil && *c.Off {
			delete(last, c.Item)
		}
	}
	var lines []string
	for _, r := range d.Rows {
		if l, ok := last[r.Key]; ok && l.Mod == r.Mod && l.Line == r.Line && l.Stock && l.Price == 0 {
			lines = append(lines, fmt.Sprintf("warning: %s/%s:%d: item %q has shop = true and no price: it stands in the shop and cannot be bought. State its price.", r.Mod, r.File, r.Line, r.Key))
		}
	}
	return lines
}
