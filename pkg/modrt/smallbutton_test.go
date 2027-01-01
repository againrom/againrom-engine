package modrt

import (
	"image"
	"strings"
	"testing"

	"againrom/internal/witness"
	"againrom/pkg/mod"
	"againrom/pkg/modui"
)

func TestTheSmallButtonOfAScript(t *testing.T) {
	picture := func(side int) string {
		return string(witness.Bytes(t, image.NewNRGBA(image.Rect(0, 0, side, side))))
	}
	load := func(source string) Result {
		t.Helper()
		r, err := Load(makeMods(t, map[string]map[string]string{"practice": {
			mod.ManifestName: practiceManifest, "main.star": source,
			mod.SettingsName: "[show]\nscope='mod'\ntype='bool'\ndefault=true\n[share]\nscope='mod'\ntype='int'\ndefault=1\nmin=0\nmax=9\n" +
				"[mode]\nscope='mod'\ntype='choice'\nchoices=['low','mid','high']\ndefault='mid'\n",
			"assets/buttons/a.png": picture(modui.ButtonSide), "assets/buttons/big.png": picture(16),
		}}), "rom1-en", nil, Options{})
		if err != nil {
			t.Fatal(source, err)
		}
		if len(r.Warnings) != 0 {
			t.Error(source, r.Warnings)
		}
		return r
	}
	const act = "def act(p):\n    ui.message('ok')\n"
	const pic = "'assets/buttons/a.png'"
	for _, c := range []struct {
		call, want string
		atRun      bool
		value      int
	}{
		{call: "ui.icon('go','Go','Axe',on_press=act)"},
		{call: "ui.icon('go','Go'," + pic + ",tip='More',off='Not now',on_press=act)"},
		{call: "ui.icon(id='go',label='Go',icon='Axe',on_press=act)"},
		{call: "ui.button('go','Go',icon='Axe',style='small',on_press=act)"},
		{call: "ui.button('go','Go',None,None,'small',act,icon='Axe')", want: badPress},
		{call: "ui.button('go','Go',off='Not now',on_press=act)"},
		{call: "ui.icon('go','Go',[" + pic + ",'Axe'],state=v.mission > 0,on_press=act)"},
		{call: "ui.icon('go',['Near','Far'],[" + pic + ",'Axe'],state=1,tip=['One','Two'],on_press=act)", value: 1},
		{call: "ui.icon('go','Go',['Axe','Bow'],setting='show')", value: 1},
		{call: "ui.icon('go','Go',['Axe','Bow','Pike'],setting='mode')", value: 1},
		{call: "ui.icon('go','Go',['Axe','Bow'],state=2,on_press=act)", want: "state 2 is not one of 0 to 1", atRun: true},
		{call: "ui.icon('go','Go',['Axe','Bow'],on_press=act)", want: manyIcons},
		{call: "ui.icon('go','Go',['Axe'],state=0,on_press=act)", want: stateIcons},
		{call: "ui.icon('go','Go',['Axe','Bow'],setting='mode')", want: "a list of 3 icons"},
		{call: "ui.icon('go','Go','Axe',setting='share')", want: "is a number"},
		{call: "ui.icon('go','Go',['Axe','Bow'],setting='typo')", want: "no setting"},
		{call: "ui.icon('go','Go',['Axe','Bow'],setting='show',on_press=act)", want: settingAlone},
		{call: "ui.icon('go','Go','Axe',line=2,on_press=act)", want: iconNoLine},
		{call: "ui.icon('go','Go','Axe',style='small',on_press=act)", want: "leave out style="},
		{call: "ui.icon('go','Go','Axe',act)", want: "takes id, label, icon by place"},
		{call: "ui.icon('go','Go',None,on_press=act)", want: smallNoIcon},
		{call: "ui.button('go','Go',style='small',on_press=act)", want: smallNoIcon},
		{call: "ui.button('go','Go',icon='Axe',on_press=act)", want: iconNoSmall},
		{call: "ui.button('go','Go',icon='Axe',style='plate',on_press=act)", want: iconNoSmall},
		{call: "ui.button('go','Go',state=1,on_press=act)", want: iconAlone},
		{call: "ui.icon('go',['A','B','C'],['Axe','Bow'],state=0,on_press=act)", want: "a list of 2 as icon= has"},
		{call: "ui.icon('go','Go','assets/buttons/none.png',on_press=act)", want: "no picture"},
		{call: "ui.icon('go','Go','assets/buttons/big.png',on_press=act)", want: "16x16 and a small button takes 32x32"},
		{call: "ui.icon('go','Go','other.png',on_press=act)", want: buttonsPlace},
	} {
		written, _, _ := strings.Cut(c.call, "(")
		r := load(act + "def page(v):\n    return ui.window('W'," + c.call + ")\nui.entry('panel','W',page)\n")
		switch checked := strings.Join(r.PageErrors, "\n"); {
		case c.want == "" || c.atRun:
			if checked != "" {
				t.Errorf("%s: the check says %s", c.call, checked)
			}
		case len(r.PageErrors) != 1 || !strings.HasPrefix(checked, "practice/main.star:4:") || !strings.Contains(checked, ": "+written+": ") || !strings.Contains(checked, c.want):
			t.Errorf("%s: the check says %q, want %q", c.call, checked, c.want)
		}
		page, err := r.Views[0].Fill(modui.View{})
		if c.want != "" {
			if err == nil || !strings.Contains(err.Error(), written+": ") || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: the page says %v, want %q", c.call, err, c.want)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.call, err)
			continue
		}
		if b := page.Children[0]; b.Value != c.value || (len(b.Faces) > 0) != (b.Style == smallStyle) || len(b.Faces) > 0 && b.Label != b.Faces[0].Label {
			t.Errorf("%s: %+v", c.call, b)
		}
	}

	r := load(act + "def page(v):\n    return ui.window('W',ui.icon('go','Go','Axxe',on_press=act),ui.icon('on','On','Long Bow',on_press=act))\nui.entry('panel','W',page)\n")
	issues, _ := r.CheckPageItems(nil, func(_, word string) bool { return word == "Long Bow" }, nil, func(string) bool { return false })
	if len(issues) != 2 || !strings.Contains(issues[0], `unknown item "Axxe"`) || !strings.HasPrefix(issues[1], "practice/main.star:4:") || !strings.Contains(issues[1], `"Long Bow" has no picture`) {
		t.Error("a word that is no item and one without a picture", issues)
	}
	// A short form under another name and without on_press=.
	r = load("tile = ui.icon\ndef on_press(p):\n    ui.message('ok')\ndef page(v):\n    return ui.window('W',tile('go','Go','Axe'))\nui.entry('panel','W',page)\n")
	if page, err := r.Views[0].Fill(modui.View{}); err != nil || len(r.PageErrors) != 0 || len(page.Children[0].Faces) != 1 {
		t.Error("the short form under another name", err, r.PageErrors)
	}
	r = load(act + "def page(v):\n    return ui.room(ui.panel((0,0),(200,200),ui.text('a')),commands=[ui.icon('go','Go','Axe',on_press=act)])\nui.entry('town','W',page)\n")
	if _, err := r.Views[0].Fill(modui.View{}); err == nil || !strings.Contains(err.Error(), "ui.icon: "+iconCommand) {
		t.Error("a small button among the commands of a room:", err)
	}
	if _, err := Load(makeMods(t, map[string]map[string]string{"practice": {mod.ManifestName: practiceManifest,
		"main.star": "def page(v):\n    return ui.window('W')\nui.entry('town','W',page,style='small')\n"}}), "rom1-en", nil, Options{}); err == nil || !strings.Contains(err.Error(), entryNoSmall) {
		t.Error("a small button of a town square:", err)
	}
	for _, place := range []string{modui.Portrait, modui.StatsBottomRight} {
		for _, c := range []struct{ body, fault string }{
			{"return None", ""},
			{"return ui.icon('go','Go'," + pic + ",on_press=act)", ""},
			{"return ui.button('go','Go',icon=" + pic + ",style='small',on_press=act)", ""},
			{"return ui.button('go','Go',on_press=act)", cornerFill(place)},
			{"return ui.window('W')", cornerFill(place)},
		} {
			r := load(act + "def corner(v):\n    " + c.body + "\nui.entry('" + place + "','Corner',corner,hero='any',key=True)\n")
			_, err := r.Views[0].Fill(modui.View{})
			if c.fault == "" {
				if len(r.PageErrors) != 0 || err != nil {
					t.Error(place, c.body, r.PageErrors, err)
				}
			} else if len(r.PageErrors) != 1 || !strings.HasPrefix(r.PageErrors[0], "practice/main.star:4:") || !strings.Contains(r.PageErrors[0], c.fault) ||
				err == nil || !strings.Contains(err.Error(), c.fault) {
				t.Error(place, c.body, r.PageErrors, err)
			}
		}
	}
	for _, place := range []string{modui.Portrait, modui.StatsTopLeft} {
		_, err := Load(makeMods(t, map[string]map[string]string{"practice": {mod.ManifestName: practiceManifest,
			"main.star": "def corner(v):\n    return None\nui.entry('" + place + "','Corner',corner,hero='any',key=True,tip='x')\n"}}), "rom1-en", nil, Options{})
		if err == nil || !strings.Contains(err.Error(), "takes no tip=") {
			t.Error(place, "a tip on the entry of a corner:", err)
		}
	}
}
