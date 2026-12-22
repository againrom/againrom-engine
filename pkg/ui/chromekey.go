package ui

import (
	"image"
	"math"
	"reflect"
	"sync"
	"time"
	"unsafe"

	"againrom/pkg/render/terrain"
	"againrom/pkg/render/text"
)

// chromeDigest is the digest of what a chrome part or the map layer draws:
// the numbers, text and flags of the data it paints, the pictures and fonts
// it names by identity, and the state of every pointer it walks. Two frames
// whose digests agree draw the same pixels at the same window size with the
// same fonts and the same book.
//
// The object window's canvas picture is counted apart: it is the one part a
// frame animates alone (the World map page's path preview), so a frame whose
// key agrees while that picture changed redraws the canvas view alone.
type chromeDigest struct {
	key, picture uint64
	canvas       bool
	// state digests the editor's own state: a value behind an interface, a
	// document and a face are named by identity.
	state bool
	// named names every pointer by identity: the source of a list, which the
	// host makes to be compared with ==.
	named bool
}

const (
	digestSeed  = 14695981039346656037
	digestPrime = 1099511628211
	// digestDepth bounds a walk over a value that names itself, so a cycle in
	// the data ends the walk rather than the frame.
	digestDepth = 24
)

var (
	popupCanvasType = reflect.TypeOf((*popupCanvas)(nil))
	imageImageType  = reflect.TypeOf((*image.Image)(nil)).Elem()
	fontType        = reflect.TypeOf((*text.Font)(nil))
	listSourceType  = reflect.TypeFor[listSource]()
	// digestIdentity names immutable layouts, art and fonts by pointer. A picture
	// is named by its own identity, never by its pixels.
	digestIdentity = map[reflect.Type]bool{
		reflect.TypeFor[*laidWindow]():                 true,
		fontType:                                       true,
		reflect.TypeOf((*BottomHUDArt)(nil)):           true,
		reflect.TypeOf((*terrain.StaticFrame)(nil)):    true,
		reflect.TypeOf((*terrain.EffectFrame)(nil)):    true,
		reflect.TypeOf((*terrain.EffectSheet)(nil)):    true,
		reflect.TypeOf((*terrain.UnitClass)(nil)):      true,
		reflect.TypeOf((*terrain.StaticClass)(nil)):    true,
		reflect.TypeOf((*terrain.StructureClass)(nil)): true,
		reflect.TypeOf((*terrain.Tileset)(nil)):        true,
		reflect.TypeOf((*terrain.Projection)(nil)):     true,
		reflect.TypeOf((*terrain.StaticSet)(nil)):      true,
		reflect.TypeOf((*terrain.StructureSet)(nil)):   true,
	}
)

// stateIdentity are the further types a digest of the editor's state names
// by pointer.
var stateIdentity = map[reflect.Type]bool{
	reflect.TypeFor[*InspectionDocument](): true,
	reflect.TypeFor[*Viewer]():             true,
	reflect.TypeFor[*editorFace]():         true,
	reflect.TypeFor[*time.Location]():      true,
}

// sum is the digest of values as one chrome part draws them.
func (d *chromeDigest) sum(values ...any) uint64 {
	key, _ := d.sumOf(false, values)
	return key
}

// ptrKey is one pointer's own identity, for a value whose target is not the
// part's to walk: a document.
func ptrKey(v any) uint64 {
	r := reflect.ValueOf(v)
	if r.Kind() != reflect.Pointer || r.IsNil() {
		return 0
	}
	return uint64(r.Pointer())
}

// sumCanvas is the digest of the object window's part: key is everything
// else and picture the canvas picture alone.
func (d *chromeDigest) sumCanvas(values ...any) (key, picture uint64) {
	return d.sumOf(true, values)
}

func (d *chromeDigest) sumOf(canvas bool, values []any) (key, picture uint64) {
	d.key, d.picture, d.canvas = digestSeed, digestSeed, canvas
	for _, v := range values {
		d.value(reflect.ValueOf(v), 0)
	}
	return d.key, d.picture
}

func (d *chromeDigest) mix(v uint64) { d.key = (d.key ^ v) * digestPrime }

func (d *chromeDigest) flag(on bool) {
	if on {
		d.mix(1)
		return
	}
	d.mix(0)
}

// mixPicture mixes the object window's canvas picture, or the part's key for
// a part that draws no canvas of its own.
func (d *chromeDigest) mixPicture(v uint64) {
	if d.canvas {
		d.picture = (d.picture ^ v) * digestPrime
		return
	}
	d.mix(v)
}

func (d *chromeDigest) str(s string) {
	d.mix(uint64(len(s)))
	for len(s) >= 8 {
		d.mix(uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
			uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56)
		s = s[8:]
	}
	var tail uint64
	for i := 0; i < len(s); i++ {
		tail |= uint64(s[i]) << (8 * i)
	}
	d.mix(tail)
}

func (d *chromeDigest) value(v reflect.Value, depth int) {
	if !v.IsValid() || depth > digestDepth {
		d.mix(0)
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		d.flag(v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		d.mix(uint64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		d.mix(v.Uint())
	case reflect.Float32:
		d.mix(uint64(math.Float32bits(float32(v.Float()))))
	case reflect.Float64:
		d.mix(math.Float64bits(v.Float()))
	case reflect.String:
		d.str(v.String())
	case reflect.Func:
		// A function names its code alone: two closures of one code compare
		// equal, so a caller whose closure carries state names that state in
		// the digest beside it.
		if v.IsNil() {
			d.mix(0)
			return
		}
		d.mix(uint64(v.Pointer()))
	case reflect.Chan, reflect.UnsafePointer, reflect.Complex64, reflect.Complex128:
		d.mix(0)
	case reflect.Interface:
		if v.IsNil() {
			d.mix(0)
			return
		}
		if p := v.Elem(); d.state && p.Kind() == reflect.Pointer {
			d.mix(uint64(p.Pointer()))
			return
		}
		d.value(v.Elem(), depth+1)
	case reflect.Pointer:
		d.pointer(v, depth)
	case reflect.Slice, reflect.Array:
		d.list(v, depth)
	case reflect.Map:
		d.mapOf(v, depth)
	case reflect.Struct:
		was := d.named
		d.named = was || d.state && v.Type() == listSourceType
		for i := 0; i < v.NumField(); i++ {
			d.value(v.Field(i), depth+1)
		}
		d.named = was
	}
}

func (d *chromeDigest) pointer(v reflect.Value, depth int) {
	if v.IsNil() {
		d.mix(0)
		return
	}
	if t := v.Type(); d.named || digestIdentity[t] || d.state && stateIdentity[t] || t.Implements(imageImageType) {
		d.mixPicture(uint64(v.Pointer()))
		return
	}
	if v.Type() == popupCanvasType {
		d.canvasOf((*popupCanvas)(v.UnsafePointer()), depth)
		return
	}
	// A pointer to a zero is not a nil one: a window's first button in focus.
	d.mix(1)
	d.value(v.Elem(), depth+1)
}

// canvasOf digests canvas c: every field but its picture, which goes to the
// picture apart when the part is the object window's.
func (d *chromeDigest) canvasOf(c *popupCanvas, depth int) {
	e := reflect.ValueOf(c).Elem()
	for i := 0; i < e.NumField(); i++ {
		if name := e.Type().Field(i).Name; name == "Picture" || name == "PictureKey" || name == "PictureDirty" {
			continue
		}
		d.value(e.Field(i), depth+1)
	}
	switch {
	case c.Picture == nil:
		d.mixPicture(0)
	case c.PictureKey != 0:
		d.mixPicture(c.PictureKey)
	default:
		b := c.Picture.Rect
		d.mixPicture(uint64(uintptr(unsafe.Pointer(c.Picture))))
		d.mixPicture(uint64(uint32(b.Dx()))<<32 | uint64(uint32(b.Dy())))
	}
}

// flatTypes caches flatDigest's answer per type.
var flatTypes sync.Map

// flatDigest reports a type whose memory is its digest: numbers, flags and
// pointers the digest names by identity, in arrays and structs, nothing it
// would walk. A slice of it is digested as its bytes in one pass; the padding
// between fields can only make two equal values differ, never the reverse.
func flatDigest(t reflect.Type) bool {
	if known, ok := flatTypes.Load(t); ok {
		return known.(bool)
	}
	flat := false
	switch t.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		flat = true
	case reflect.Pointer:
		flat = digestIdentity[t] || t.Implements(imageImageType)
	case reflect.Array:
		flat = flatDigest(t.Elem())
	case reflect.Struct:
		flat = true
		for i := 0; i < t.NumField() && flat; i++ {
			flat = flatDigest(t.Field(i).Type)
		}
	}
	flatTypes.Store(t, flat)
	return flat
}

// memory mixes b eight bytes at a time.
func (d *chromeDigest) memory(b []byte) {
	for len(b) >= 8 {
		d.mix(uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
			uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56)
		b = b[8:]
	}
	var tail uint64
	for i := range b {
		tail |= uint64(b[i]) << (8 * i)
	}
	d.mix(tail)
}

func (d *chromeDigest) list(v reflect.Value, depth int) {
	n := v.Len()
	d.mix(uint64(n))
	if n == 0 {
		return
	}
	// The object window's part sends a picture to its own digest, so there a
	// slice is read as memory only when it holds plain numbers.
	elem := v.Type().Elem()
	plain := !d.canvas || elem.Kind() != reflect.Struct && elem.Kind() != reflect.Array && elem.Kind() != reflect.Pointer
	if v.Kind() == reflect.Slice && v.UnsafePointer() != nil && plain && flatDigest(elem) {
		d.memory(unsafe.Slice((*byte)(v.UnsafePointer()), n*int(elem.Size())))
		return
	}
	for i := 0; i < n; i++ {
		d.value(v.Index(i), depth+1)
	}
}

func (d *chromeDigest) mapOf(v reflect.Value, depth int) {
	if v.IsNil() {
		d.mix(0)
		return
	}
	d.mix(uint64(v.Len()))
	// A map has no order: the entries are added, so the digest is the same
	// whichever order the walk reads them in.
	var sum uint64
	iter := v.MapRange()
	for iter.Next() {
		var sub chromeDigest
		sub.key, sub.picture, sub.canvas, sub.state = digestSeed, digestSeed, d.canvas, d.state
		sub.value(iter.Key(), depth+1)
		sub.value(iter.Value(), depth+1)
		sum += sub.key
	}
	d.mix(sum)
}
