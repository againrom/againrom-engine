package game

import "testing"

func TestWorldMapMarkerPictureLookup(t *testing.T) {
	data := &globalMapData{
		Objects: []globalMapObject{
			{Valid: true, Picture: "Tower"},
			{Valid: true, Picture: "Nothing"},
			{Valid: false, Picture: "Tower"},
			{Valid: true, Picture: ""},
		},
		Missions: map[int]int{1: 0, 2: 1, 3: 2, 4: 3, 5: 9, 6: -1},
	}
	cases := []struct {
		name    string
		data    *globalMapData
		mission int
		want    string
		ok      bool
	}{
		{"valid picture", data, 1, "Tower", true},
		{"nothing picture", data, 2, "", false},
		{"invalid object", data, 3, "", false},
		{"empty picture", data, 4, "", false},
		{"object out of range", data, 5, "", false},
		{"negative object", data, 6, "", false},
		{"mission without object", data, 7, "", false},
		{"no registry", nil, 1, "", false},
	}
	for _, c := range cases {
		got, ok := worldMapMarkerPicture(c.data, c.mission)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: worldMapMarkerPicture = %q, %v; want %q, %v", c.name, got, ok, c.want, c.ok)
		}
		if has := worldMapMarkerHasPicture(c.data, c.mission); has != c.ok {
			t.Errorf("%s: worldMapMarkerHasPicture = %v, want %v", c.name, has, c.ok)
		}
	}
}

// The sweep's own picture test once ignored Valid; an invalid object named a
// picture there and none in the lookup. Both now read one name rule.
func TestMarkerPictureNamedRule(t *testing.T) {
	for name, want := range map[string]bool{"": false, "nothing": false, "NOTHING": false, "Tower": true} {
		if got := markerPictureNamed(name); got != want {
			t.Errorf("markerPictureNamed(%q) = %v, want %v", name, got, want)
		}
	}
}
