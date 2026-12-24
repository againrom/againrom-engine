//go:build darwin

package soundoutput

import (
	"structs"
	"sync"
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

type propertyReader func(object uint32, address *propertyAddress, qualifierSize uint32, qualifier unsafe.Pointer, size *uint32, data *uint32) int32

// readProperty is Core Audio's reader of a property, nil without one.
var readProperty = sync.OnceValue(func() (get propertyReader) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	at, err := purego.Dlsym(lib, "AudioObjectGetPropertyData")
	if err != nil {
		return nil
	}
	purego.RegisterFunc(&get, at)
	return get
})

// present asks Core Audio for the default output device, whose number is 0
// when there is none.
func present() bool {
	get := readProperty()
	if get == nil {
		return true
	}
	address := propertyAddress{selector: defaultOutputDevice, scope: globalScope}
	device, size := uint32(0), uint32(4)
	return get(systemObject, &address, 0, nil, &size, &device) != 0 || device != 0
}
