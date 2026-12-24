//go:build darwin

package soundoutput

import (
	"structs"
	"unsafe"

	"github.com/ebitengine/purego"
)

// propertyAddress is Core Audio's AudioObjectPropertyAddress.
type propertyAddress struct {
	_                        structs.HostLayout
	selector, scope, element uint32
}

const (
	systemObject        = 1
	defaultOutputDevice = 0x644f7574 // 'dOut'
	globalScope         = 0x676c6f62 // 'glob'
)

// present asks Core Audio for the default output device, whose number is 0
// when there is none.
func present() bool {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return true
	}
	at, err := purego.Dlsym(lib, "AudioObjectGetPropertyData")
	if err != nil {
		return true
	}
	var get func(object uint32, address *propertyAddress, qualifierSize uint32, qualifier unsafe.Pointer, size *uint32, data *uint32) int32
	purego.RegisterFunc(&get, at)
	address := propertyAddress{selector: defaultOutputDevice, scope: globalScope}
	device, size := uint32(0), uint32(4)
	return get(systemObject, &address, 0, nil, &size, &device) != 0 || device != 0
}
