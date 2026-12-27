package sim

import (
	"reflect"
	"slices"
)

func init() {
	worldMethods = append(worldMethods, "LiveHero", "LiveSettings", "LiveValue", "MaySetLive", "SeatLiveSettings", "SetLiveHost")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "SeatLiveSettings", "SetLiveHost")
	id, field := reflect.ValueOf(EntityID(7)), reflect.ValueOf(int32(0))
	worldArgReaders["LiveHero"] = []reflect.Value{id}
	worldArgReaders["LiveValue"] = []reflect.Value{id, field}
	worldArgReaders["MaySetLive"] = []reflect.Value{reflect.Zero(reflect.TypeFor[Command]())}
}
