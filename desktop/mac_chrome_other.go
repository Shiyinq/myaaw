//go:build !darwin

package main

import "unsafe"

func readMacTrafficLightsRect(_ unsafe.Pointer) (macTrafficLightsRect, bool) {
	return macTrafficLightsRect{}, false
}
