package sav

// Reading a save knows two bounds, a guard against a broken or hostile file.
// Writing knows none: a save is never refused for its size.
const (
	// MaxSaveFile bounds the compressed input.
	MaxSaveFile = 256 << 20
	// MaxSaveData is the most bytes one part of that file may unpack to.
	MaxSaveData = 1 << 30
	// MaxSaveUnits is the same bound told in units of a stack: a town file's
	// packs unpack to one value of up to 256 bytes for each.
	MaxSaveUnits = MaxSaveData / 256
)
