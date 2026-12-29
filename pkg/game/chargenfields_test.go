package game

import (
	"image"
	"slices"
	"strings"
	"testing"

	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/ui"
	"againrom/pkg/vfs"
)

// Every way into New Character, in both games, shows the text fields the
// original's page has in that mode and takes typing in no other: the campaign
// asks the name alone, and the second game outside the campaign also asks the
// clan (R2-ENGINE-284).
func TestNewCharacterAsksTheFieldsOfItsMode(t *testing.T) {
	fsys, err := vfs.Open(nil, []string{t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{base.ROM1EN, base.ROM1RU, base.ROM2EN, base.ROM2RU} {
		profile, ok := base.Find(id)
		if !ok {
			t.Fatalf("no profile %s", id)
		}
		f := &FrontEnd{InstallResources: InstallResources{
			Archives: &Archives{Containers: fsys, Base: base.Match{Profile: profile}},
			Table:    &mapload.Table{},
			Humans:   fourBaseHumans(),
			Bodies:   data.NewBodyList("unarmed", "mage"),
			Maps:     []MapEntry{{Source: "kv1.alm", Name: "B", Mission: 1}},
			ChargenAssets: &ChargenAssets{Prompt: "Name:", ClanPrompt: "Clan:",
				Presentation: &ui.ChargenPresentation{Layout: GeneratorDescription(profile)}},
		}}
		second := profile.Game == base.GameROM2
		ways := []struct {
			name    string
			outside bool
			model   func() *ui.Chargen
		}{
			{"a new campaign", false, func() *ui.Chargen { return f.newGameChargen(0).Model }},
			{"the command line's mission", false, func() *ui.Chargen { return ui.NewChargen(f.ChargenSetup()) }},
			// Host, join and the list's own New share the character list.
			{"a new character file", true, func() *ui.Chargen {
				return f.characterFiles(CharacterStore{Dir: t.TempDir()}).New().Model
			}},
		}
		for _, way := range ways {
			t.Run(id+"/"+way.name, func(t *testing.T) {
				want := []string{ui.ChargenControlName}
				if second && way.outside {
					want = append(want, "clan")
				}
				model := way.model()
				app := ui.NewApp("t", nil, nil, nil)
				if err := app.OpenChargen(model, nil); err != nil {
					t.Fatal(err)
				}
				state, ok := app.HeadlessChargenState()
				if !ok {
					t.Fatal("no generator page")
				}
				var shown []string
				for _, c := range state.Controls {
					if c.Kind == ui.ChargenControlName || c.Kind == "clan" {
						shown = append(shown, c.Kind)
					}
				}
				if !slices.Equal(shown, want) {
					t.Fatalf("fields shown %v, want %v", shown, want)
				}
				typ := func(s string) {
					if err := app.HeadlessType(s, false); err != nil {
						t.Fatal(err)
					}
				}
				click := func(p image.Point) {
					x, y, ok := app.HeadlessNativePoint(p)
					if !ok {
						t.Fatalf("point %v is not in the window", p)
					}
					for _, edge := range []string{"press", "release"} {
						if err := app.HeadlessPointer(edge, x, y); err != nil {
							t.Fatal(err)
						}
					}
				}
				for i := 0; i < 16 && model.NameText() != ""; i++ {
					if err := app.HeadlessType("", true); err != nil {
						t.Fatal(err)
					}
				}
				typ("a")
				if err := app.HeadlessKey("down"); err != nil {
					t.Fatal(err)
				}
				typ("b")
				name, clan := "a", ""
				if second {
					// (380,452) lies under the name line of the campaign and
					// inside the clan field outside it; (380,423) and
					// (380,447) lie inside the name field of each mode.
					click(image.Pt(380, 452))
					typ("c")
					y := 447
					if way.outside {
						y = 423
					}
					click(image.Pt(380, y))
					typ("d")
					name, clan = "abcd", ""
					if way.outside {
						name, clan = "ad", "bc"
					}
				}
				if got := model.NameText(); got != name || model.ClanText() != clan {
					t.Fatalf("name %q clan %q, want %q and %q", got, model.ClanText(), name, clan)
				}
				res, ok := model.Result()
				if !ok || strings.Contains(res.Name, ui.ClanSeparator) != (clan != "") {
					t.Fatalf("stored name %q, %v; clan %q", res.Name, ok, clan)
				}
			})
		}
	}
}
