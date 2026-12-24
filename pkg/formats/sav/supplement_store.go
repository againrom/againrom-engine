package sav

import "fmt"

// NewSupplement is an empty state for the engine's leaves alone, the form a
// file other than a SAV carries them in.
func NewSupplement() DocumentStateData {
	return DocumentStateData{RootKind: 17, DirectoryRecords: []CityStateDirectoryData{{Path: "/" + supplementDirectory, Kind: 17}}}
}

// EncodeSupplement is state, a NewSupplement with leaves, as the state store
// a SAV holds.
func EncodeSupplement(state DocumentStateData) ([]byte, error) {
	s, err := cityStateFromData(CityStateData{RootKind: state.RootKind, DirectoryRecords: state.DirectoryRecords, ValueRecords: state.ValueRecords}, 2)
	if err != nil {
		return nil, err
	}
	shape, err := supplementShape(s)
	if err != nil {
		return nil, err
	}
	return serializeStateStore(s, shape)
}

// DecodeSupplement reads EncodeSupplement's store and refuses any record but
// the engine's leaves. No game writes that store, so a deleted record is
// passed over.
func DecodeSupplement(raw []byte) (DocumentStateData, error) {
	s, err := parseStateStore(raw, false, 1, -1, func(s *cityState) error { _, err := supplementShape(s); return err })
	if err != nil {
		return DocumentStateData{}, err
	}
	return parsedStateData(s), nil
}

func supplementShape(s *cityState) ([]stateDirectory, error) {
	shape, err := placeSupplementLeaves(s, []stateDirectory{{directory: supplementDirectory}}, cityForm)
	if err != nil {
		return nil, err
	}
	if _, ok := s.directoryKinds["/"+supplementDirectory]; !ok || len(s.directoryKinds) != 1 || len(shape[0].children) != len(s.values) {
		return nil, fmt.Errorf("sav: the supplement holds more than the engine's leaves")
	}
	return shape, nil
}

// BoundActorFragment refuses a fragment whose actor's things pass the bounds
// of an actor archive.
func BoundActorFragment(data DocumentFragment) error {
	objects, err := fragmentObjects(data)
	if err != nil {
		return err
	}
	return boundActorThings(objects[data.Actor-1])
}
