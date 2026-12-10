package base

import (
	"fmt"
	"reflect"

	"againrom/pkg/rowtable"
)

// CheckEditions reports the first name of a game's edition that a table
// built with rowtable.New does not carry.
func CheckEditions() error {
	for _, row := range games {
		e := reflect.ValueOf(row.Edition)
		for _, t := range rowtable.Tables() {
			if name := e.FieldByName(t.Field).String(); !t.Has(name) {
				return fmt.Errorf("base: game %q names %s row %q, which no row carries", row.Game, t.Name, name)
			}
		}
	}
	return nil
}
