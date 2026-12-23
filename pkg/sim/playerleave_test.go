package sim

import (
	"reflect"
	"slices"
)

func init() {
	worldMethods = append(worldMethods, "SetNetworkSession", "SetLeaveWriter", "PlayerLeft")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "SetNetworkSession", "SetLeaveWriter")
	worldArgReaders["PlayerLeft"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
}
