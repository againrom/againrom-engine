package mod

import (
	"strings"
	"testing"
)

// A row with a key adds a material: its word is one text or the forms of one,
// another row changes it by the key, and a row that says half of it, a base
// the game lacks and a key that is there already are refused.
func TestAModAddsAMaterial(t *testing.T) {
	const src = "[[factor]]\nkey = \"damascus\"\nname = \"material.damascus\" # the word\nbase = \"Steel\"\nprice = 4\n"
	materials := []string{"Iron", "Steel"}
	read := func(id, src, text string) (FactorData, error) {
		var d Data
		err := readFactors(DataReader{Mod: id, Lang: "en", Text: func(string) (string, bool) { return text, text != "" }}, &d, FactorsFile, []byte(src))
		return d.Factors, err
	}
	d, err := read("smith", src, "Damascus")
	if err != nil || len(d.Rows) != 1 || len(d.Rows[0].Words) != 1 || d.Rows[0].Words[0] != "Damascus" || d.Rows[0].Key() != (FactorKey{MaterialFactors, "damascus"}) {
		t.Fatalf("the added material reads as %+v, %v", d.Rows, err)
	}
	kind, _ := WrittenKind(FactorsFile)
	if out, err := kind.Write(FactorsFile, []byte(src), Data{Factors: d}); err != nil || string(out) != src {
		t.Fatalf("an unchanged file is written as %q, %v", out, err)
	}
	if forms, err := read("smith", src, "Булатный|Булатная | Булатное|Булатные"); err != nil || len(forms.Rows[0].Words) != 4 || forms.Rows[0].Words[1] != "Булатная" {
		t.Fatalf("four forms read as %+v, %v", forms.Rows, err)
	}
	for _, text := range []string{"", "a|b|c|d|e", "a||b", strings.Repeat("x", 41)} {
		if _, err := read("smith", src, text); err == nil {
			t.Errorf("the word %q is taken", text)
		}
	}
	for body, says := range map[string]string{
		"key = \"damascus\"\nprice = 4\n":                                           "key, name and base together",
		"material = \"Steel\"\nbase = \"Iron\"\nprice = 4\n":                        "key, name and base together",
		"key = \"damascus\"\nmaterial = \"Steel\"\nname = \"n\"\nbase = \"Iron\"\n": "one material or one tier",
	} {
		if _, err := read("smith", "[[factor]]\n"+body, "Damascus"); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%q: %v; want a refusal with %q", body, err, says)
		}
	}

	merged := func(second string) ([]FactorRow, error) {
		more, err := read("dear", second, "Other")
		if err != nil {
			t.Fatal(err)
		}
		rows, _, err := MergeFactors(FactorData{Rows: append(append([]FactorRow(nil), d.Rows...), more.Rows...)}, materials, nil)
		return rows, err
	}
	rows, err := merged("[[factor]]\nmaterial = \"damascus\"\nweight = 0.5\n")
	if err != nil || len(rows) != 1 {
		t.Fatalf("a second mod changes the material: %+v, %v", rows, err)
	}
	price, _ := rows[0].Factor(0)
	if weight, _ := rows[0].Factor(1); price != 4 || weight != 0.5 || rows[0].Added != "damascus" || rows[0].Base != "Steel" {
		t.Errorf("the changed material is %+v", rows[0])
	}
	for second, says := range map[string]string{
		src: "is there already",
		"[[factor]]\nkey = \"glass\"\nname = \"n\"\nbase = \"damascus\"\n": "is not one of",
		"[[factor]]\nmaterial = \"glass\"\nprice = 2\n":                    "damascus",
	} {
		if _, err := merged(second); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%q: %v; want a refusal with %q", second, err, says)
		}
	}
}

// A factor row is read with its fractions, written back byte for byte and
// merged factor by factor; a value out of bounds, a row of no factor or no
// single name, an entry the game lacks and two unordered mods on one factor
// are refused, and no other file takes a fraction.
func TestAModStatesTheFactorsOfAMaterialAndATier(t *testing.T) {
	materials, tiers := []string{"Iron", "Steel", "Adamantium"}, []string{"Common", "Elven"}
	read := func(id, src string) FactorData {
		t.Helper()
		d, err := ParseFactors(id, FactorsFile, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	const src = "# light\n[[factor]]\nmaterial = \"Adamantium\" # the best\nprice    = 10\nweight   = 0.5\n\n[[factor]]\ntier = \"Elven\"\nmana = 6\n"
	light := read("light", src)
	kind, _ := WrittenKind(FactorsFile)
	if out, err := kind.Write(FactorsFile, []byte(src), Data{Factors: light}); err != nil || string(out) != src {
		t.Fatalf("an unchanged file is written as %q, %v", out, err)
	}
	changed := read("light", src)
	if err := changed.Rows[0].SetFactor(1, 0.25); err != nil {
		t.Fatal(err)
	}
	changed.Rows[0].ClearFactor(0)
	out, err := kind.Write(FactorsFile, []byte(src), Data{Factors: changed})
	if err != nil {
		t.Fatal(err)
	}
	back := read("light", string(out)).Rows
	weight, _ := back[0].Factor(1)
	if _, priced := back[0].Factor(0); len(back) != 2 || weight != 0.25 || priced || !strings.Contains(string(out), "# the best") {
		t.Fatalf("the changed file is %q", out)
	}

	for body, says := range map[string]string{
		"material = \"Iron\"\nweight = 2147483647.5\n":      ":3: weight is 2147483647.5; use 0 to 2147483647",
		"tier = \"Elven\"\nprice = -1\n":                    ":3: price is -1; use 0 to 2147483647",
		"material = \"Iron\"\nprice = \"2\"\n":              ":3: price must be a number",
		"material = \"Iron\"\nprice = 1e3\n":                ":3: ",
		"material = \"Iron\"\n":                             "changes nothing",
		"price = 2\n":                                       "one material or one tier",
		"material = \"Iron\"\ntier = \"Elven\"\nmana = 1\n": "one material or one tier",
		"material = \"Iron\"\nhardness = 0.5\n":             "unknown key",
	} {
		if _, err := ParseFactors("m", FactorsFile, []byte("[[factor]]\n"+body)); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%q: %v; want a refusal with %q", body, err, says)
		}
	}
	if _, err := ParseObjects("m", ObjectsFile, []byte("[[object]]\nkey = 0.5\n")); err == nil || !strings.Contains(err.Error(), "only decimal integers") {
		t.Errorf("another file takes a fraction: %v", err)
	}

	both := func(second string, order Precedence) ([]FactorRow, []Override, error) {
		rows := append(append([]FactorRow(nil), light.Rows...), read("dear", second).Rows...)
		return MergeFactors(FactorData{Rows: rows, Order: order}, materials, tiers)
	}
	rows, over, err := both("[[factor]]\nmaterial = \"Adamantium\"\ndefence = 2\n", nil)
	if err != nil || len(rows) != 2 || len(over) != 0 {
		t.Fatalf("two mods on two factors: %+v %v %v", rows, over, err)
	}
	weight, _ = rows[0].Factor(1)
	defence, _ := rows[0].Factor(4)
	if weight != 0.5 || defence != 2 || rows[0].FactorSource(1).Mod != "light" || rows[0].FactorSource(4).Mod != "dear" {
		t.Fatalf("two mods on two factors: %+v", rows[0])
	}
	for _, same := range []string{"[[factor]]\nmaterial = \"Adamantium\"\nweight = 2\n", "[[factor]]\ntier = \"Elven\"\nmana = 2\n"} {
		if _, _, err := both(same, nil); err == nil || !strings.Contains(err.Error(), `"light"`) || !strings.Contains(err.Error(), `"dear"`) {
			t.Errorf("two unordered mods on one factor: %v", err)
		}
		rows, over, err := both(same, Precedence{"dear": {"light"}})
		if err != nil || len(over) != 1 {
			t.Fatalf("the later mod: %v %v", over, err)
		}
		if w, _ := rows[0].Factor(1); w != 2 && rows[1].Factors[6] != 2 {
			t.Errorf("the later mod's factor is lost: %+v", rows)
		}
	}
	for src, says := range map[string]string{
		"[[factor]]\nmaterial = \"Tin\"\nprice = 2\n": `material "Tin" is not one of Iron, Steel, Adamantium`,
		"[[factor]]\ntier = \"Good\"\nprice = 2\n":    `tier "Good" is not one of Common, Elven`,
	} {
		if _, _, err := MergeFactors(read("m", src), materials, tiers); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("an entry the game lacks: %v", err)
		}
	}
}
