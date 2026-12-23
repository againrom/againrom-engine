package sim

import (
	"reflect"
	"slices"
)

func init() {
	worldMethods = append(worldMethods, "SetNetworkSession", "SetLeaveWriter", "PlayerLeft", "PlayerLeaving", "SessionWords", "RestoreSession", "ClearSeat", "EnterMember")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "SetNetworkSession", "SetLeaveWriter", "RestoreSession", "ClearSeat", "EnterMember")
	worldArgReaders["PlayerLeft"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
	worldArgReaders["PlayerLeaving"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
}
