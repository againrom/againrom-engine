package mod

import "testing"

func TestModFileState(t *testing.T) {
	want := map[string]struct {
		state  bool
		reason string
	}{
		"factors":                        {true, "material and tier multipliers"},
		"items":                          {true, "item definitions and prices"},
		"characters":                     {true, "character definitions"},
		"screens":                        {true, "a menu action can abandon or restart the mission"},
		"companions":                     {true, "chapter companions"},
		"spells":                         {true, "spell effects"},
		"body sheets":                    {true, "body names referenced by units"},
		"weapon bodies":                  {true, "weapon to body mapping"},
		"terrain":                        {true, "terrain groups used by maps"},
		"globals":                        {true, "saved variables"},
		"documents":                      {true, "document registers and read entries"},
		"dolls":                          {true, "face numbers used by heroes"},
		"missions":                       {true, "mission numbers and maps"},
		"towns":                          {true, "town services and offers"},
		"speakers":                       {true, "dialogue speaker records"},
		"structures":                     {true, "building definitions"},
		"objects":                        {true, "map object definitions"},
		"creatures":                      {true, "unit definitions"},
		"settings":                       {false, "declarations alone apply no rules"},
		"state":                          {true, "mission, campaign and hero values"},
		"button pictures":                {false, "a picture alone defines no rules"},
		"manifest":                       {false, "metadata alone defines no rules"},
		"entry script":                   {false, "script effects are tracked on execution"},
		"script modules":                 {false, "only loaded code can apply rules"},
		"strings":                        {false, "translated text only"},
		"mission maps":                   {false, "maps have their own save check"},
		"mission pages":                  {false, "mission text only"},
		"mission dialogues":              {true, "replies give things and set values, so a mod of dialogue files alone is named by the save; beside numbered maps the maps have their own check"},
		"map variable numbers and names": {false, "editor labels only"},
		"install pictures":               {false, "picture replacement"},
		"install sounds":                 {false, "sound replacement"},
		"install texts":                  {false, "FilesChangeState covers installed text overrides"},
		"install registries":             {false, "FilesChangeState covers registry overrides"},
		"map by number":                  {false, "numbered maps have their own save check"},
		"read-me":                        {false, "instructions for people"},
	}
	for _, k := range TreeKinds() {
		row, ok := want[k.Name]
		if !ok || row.reason == "" {
			t.Errorf("classify mod file %q once and explain its effect on saves", k.Name)
		} else if k.State != row.state {
			t.Errorf("%s: set State to %t (%s)", k.Name, row.state, row.reason)
		}
		delete(want, k.Name)
	}
	for name := range want {
		t.Errorf("restore mod file kind %q or remove its obsolete save expectation", name)
	}
}
