package alm

import "sync/atomic"

// opens is the observer of whole-map decodes; nil outside a test.
var opens atomic.Pointer[func([]byte)]

// ObserveOpens calls f with the bytes of every whole-map decode until stop is
// called. A test counts decodes with it; the bytes are read only.
func ObserveOpens(f func([]byte)) (stop func()) {
	opens.Store(&f)
	return func() { opens.Store(nil) }
}
