package mod

import (
	"fmt"
	"strconv"
	"strings"

	"againrom/pkg/locale"
)

// SettingData is the settings a mod declares, in file order.
type SettingData struct {
	Settings []Setting
}

// writeSettings is the settings kind's writer: source made to hold
// d.Settings.Settings, each [table] kept where it stands with its lines but
// for the keys it changes. A setting the source does not hold is appended;
// one d lacks leaves with its table.
func writeSettings(rel string, source []byte, d Data) ([]byte, error) {
	return writeRowFile(source, d.Settings.Settings, rowFile[[]Setting]{
		parse: func(b []byte) ([]Setting, error) { return ParseSettings(b) },
		rows:  settingSourceRows,
		wrap: func(err error) error {
			return refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", rel, err), err, rel)
		},
	})
}

// settingSourceRows is the settings as the row writer sees them: a setting is
// a plain table named by its key.
func settingSourceRows(list []Setting) ([]sourceRow, error) {
	return sourceRowsOf(list, nil, func(s Setting, p *rowPairs) sourceRow {
		if label, err := settingLabelValue(s.Labels); label != "" || err != nil {
			p.value("label", label, err)
		}
		if s.Scope != "" {
			p.text("scope", s.Scope)
			if s.RuleOnly {
				p.raw("editable", "false")
			}
		}
		p.text("type", s.Kind.String())
		switch s.Kind {
		case KindInt:
			p.raw("default", strconv.FormatInt(s.Default.Int, 10))
			p.raw("min", strconv.FormatInt(s.Min, 10))
			p.raw("max", strconv.FormatInt(s.Max, 10))
		case KindBool:
			p.raw("default", strconv.FormatBool(s.Default.Bool))
		case KindChoice:
			p.text("default", s.Default.Str)
			p.texts("choices", s.Choices)
		}
		return sourceRow{table: s.Key, identity: s.Key, plain: true}
	})
}

// settingLabelValue is the label pair's value: a string for a label of the
// reference language alone, else a table of the languages' labels; "" for
// none.
func settingLabelValue(labels map[string]string) (string, error) {
	var parts []string
	for _, l := range locale.All() {
		if v := labels[l.Code]; v != "" {
			q, err := writeString(v)
			if err != nil {
				return "", refuseIn("editor.mod.wrap.field", fmt.Errorf("%s: %w", l.Code, err), err, l.Code)
			}
			parts = append(parts, l.Code+" = "+q)
		}
	}
	switch {
	case len(parts) == 0:
		return "", nil
	case len(parts) == 1 && labels[locale.Fallback] != "":
		return writeString(labels[locale.Fallback])
	}
	return "{ " + strings.Join(parts, ", ") + " }", nil
}
