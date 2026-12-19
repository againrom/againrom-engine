package words

import (
	"errors"
	"strings"
	"testing"

	"againrom/pkg/mod"
)

// A mistake in a mission, town or item file reads in Russian, names the file
// and the line, and every word has the figures its refusal carries.
func TestModRowRefusalsReadInRussian(t *testing.T) {
	look := func(string) (string, bool) { return "", false }
	missions := func(src string) error {
		_, err := mod.ParseMissions("m", mod.MissionsFile, []byte(src), look, "en")
		return err
	}
	towns := func(src string) error {
		_, _, err := mod.ParseTowns("m", mod.TownsFile, []byte(src))
		return err
	}
	items := func(src string) error {
		_, err := mod.ParseItems("m", mod.ItemsFile, []byte(src), look, "en")
		return err
	}
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"mission outside table": {missions("key = \"a\"\n"), "строка 1"},
		"mission wrong type":    {missions("[[mission]]\nnumber = \"x\"\n"), "number должно быть целым числом"},
		"mission syntax":        {missions("[[mission]\n"), "файл data/missions.toml"},
		"mission bad choice":    {missions("[[mission]]\nkind = \"swap\"\n"), "допустимо"},
		"town unknown table":    {towns("[[city]]\nid = 1\n"), "неизвестная таблица"},
		"town range":            {towns("[[town]]\nid = 0\n"), "допустимо от 1 до"},
		"item unknown key":      {items("[[item]]\nkey = \"a\"\nbogus = 1\n"), "неизвестный ключ"},
		"item missing key":      {items("[[change]]\nprice = 1\n"), "нет ключа item"},
	} {
		var r *Refusal
		if !errors.As(c.err, &r) {
			t.Errorf("%s: %v is no refusal", name, c.err)
			continue
		}
		got := r.Worded(For("ru"))
		if strings.Contains(got, "%!") || !strings.Contains(got, c.want) || !strings.Contains(got, "data/") {
			t.Errorf("%s: %q lacks %q", name, got, c.want)
		}
	}
}
