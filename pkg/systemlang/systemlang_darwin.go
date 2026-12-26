//go:build darwin

package systemlang

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const foundation = "/System/Library/Frameworks/Foundation.framework/Foundation"

// preferred is the first of NSLocale's preferredLanguages, read through the
// Objective-C runtime without cgo.
func preferred() string {
	if _, err := purego.Dlopen(foundation, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return ""
	}
	class := objc.GetClass("NSLocale")
	if class == 0 {
		return ""
	}
	first := objc.ID(class).Send(objc.RegisterName("preferredLanguages")).Send(objc.RegisterName("firstObject"))
	if first == 0 {
		return ""
	}
	return objc.Send[string](first, objc.RegisterName("UTF8String"))
}
