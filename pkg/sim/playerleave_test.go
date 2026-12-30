package sim

import (
	"reflect"
	"slices"
)

func init() {
	worldMethods = append(worldMethods, "SetNetworkSession", "SetLeaveWriter", "PlayerLeft", "PlayerLeaving", "PlayerDisconnected", "RemoveDisconnectedPlayer", "SessionWords", "RestoreSession", "ClearSeat", "EnterMember", "RaisedDialogue", "RaisedDialogues")
	slices.Sort(worldMethods)
	worldWriters = append(worldWriters, "SetNetworkSession", "SetLeaveWriter", "RemoveDisconnectedPlayer", "RestoreSession", "ClearSeat", "EnterMember")
	worldArgReaders["PlayerDisconnected"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
	worldArgReaders["PlayerLeft"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
	worldArgReaders["RaisedDialogue"] = []reflect.Value{reflect.ValueOf(int32(0)), reflect.ValueOf(uint32(0))}
	worldArgReaders["PlayerLeaving"] = []reflect.Value{reflect.ValueOf(uint32(SelfSlot))}
}
