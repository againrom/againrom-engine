// Package rowtable is the one table of values an edition names by one of its
// string fields. A name no row carries is refused, never answered by the
// first row or a zero value. It imports only the standard library.
package rowtable

import "fmt"

// Row is one value of a named table.
type Row[T any] struct {
	Name  string
	Value T
}

// Rows is a table of named rows.
type Rows[T any] struct {
	table string
	rows  []Row[T]
}

// Table is a registered table seen from the edition check: the Edition field
// that names its rows and whether it carries a name.
type Table struct {
	Name, Field string
	Has         func(name string) bool
}

var registered []Table

// New is the table called table, whose rows an edition names by its field
// Field, and registers it for Tables. An empty field leaves it unregistered,
// for a table read by callers that already hold a row's name.
func New[T any](table, field string, rows ...Row[T]) *Rows[T] {
	r := &Rows[T]{table: table, rows: rows}
	if field != "" {
		registered = append(registered, Table{table, field, func(name string) bool { _, ok := r.Named(name); return ok }})
	}
	return r
}

// Tables are the registered tables in build order.
func Tables() []Table { return registered }

// Named is the value of the row called name, and whether there is one.
func (r *Rows[T]) Named(name string) (T, bool) {
	for _, row := range r.rows {
		if row.Name == name {
			return row.Value, true
		}
	}
	var zero T
	return zero, false
}

// Of is the value of the row called name. A name without a row panics: the
// check at start refuses an edition that names one.
func (r *Rows[T]) Of(name string) T {
	v, ok := r.Named(name)
	if !ok {
		panic(fmt.Sprintf("rowtable: no %s row named %q", r.table, name))
	}
	return v
}

// Rows are the table's rows in order.
func (r *Rows[T]) Rows() []Row[T] { return r.rows }
