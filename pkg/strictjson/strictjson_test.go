package strictjson

import (
	"strings"
	"testing"
)

type sample struct {
	Name string `json:"name"`
}

func TestDecode(t *testing.T) {
	cases := []struct {
		name     string
		data     string
		trailing Trailing
		wantRest string
		wantErr  string
	}{
		{"plain", `{"name":"a"}`, Rest, "", ""},
		{"ignored trailing", `{"name":"a"} x`, Ignore, "", ""},
		{"more trailing", `{"name":"a"} {"name":"b"}`, More, `{"name":"b"}`, ""},
		{"more misses a stray brace", `{"name":"a"} }`, More, "", ""},
		{"rest finds a stray brace", `{"name":"a"} }`, Rest, "}", ""},
		{"rest trims space", "{\"name\":\"a\"}\n \n", Rest, "", ""},
		{"unknown field", `{"nom":"a"}`, Rest, "", "label: json: unknown field"},
		{"syntax", `{`, Rest, "", "label: "},
	}
	for _, c := range cases {
		v, rest, err := Decode[sample]([]byte(c.data), "label", c.trailing)
		if c.wantErr != "" {
			if err == nil || !strings.HasPrefix(err.Error(), c.wantErr) || v != nil {
				t.Errorf("%s: got %v, %v", c.name, v, err)
			}
			continue
		}
		if err != nil || v.Name != "a" || string(rest) != c.wantRest {
			t.Errorf("%s: got %v, %q, %v", c.name, v, rest, err)
		}
	}
}
