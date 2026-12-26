package main

import (
	"testing"

	"againrom/pkg/ui/widgetkit"
)

// At a display scale the starter lays out in device pixels.
func TestStarterWindowLaysOutInDevicePixels(t *testing.T) {
	old := widgetkit.MonitorDeviceScale
	t.Cleanup(func() { widgetkit.MonitorDeviceScale = old })
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		widgetkit.MonitorDeviceScale = func() float64 { return scale }
		w := &window{a: &app{}}
		gw, gh := w.LayoutF(frontW, frontH)
		if gw != frontW*scale || gh != frontH*scale || w.scale != scale || w.size.Device.X != int(frontW*scale) {
			t.Errorf("scale %v: LayoutF %v x %v, scale %v on %v", scale, gw, gh, w.scale, w.size.Device)
		}
	}
}
