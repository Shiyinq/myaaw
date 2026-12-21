//go:build darwin

package main

/*
#cgo darwin CFLAGS: -x objective-c -fobjc-arc
#cgo darwin LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>
#include <math.h>

typedef struct {
	double left;
	double top;
	double right;
	double bottom;
	int valid;
} MyaawMacTrafficLights;

static MyaawMacTrafficLights myaawReadTrafficLights(void *windowPtr) {
	MyaawMacTrafficLights out = {0, 0, 0, 0, 0};
	if (windowPtr == NULL) {
		return out;
	}
	__block MyaawMacTrafficLights measured = {0, 0, 0, 0, 0};
	void (^measure)(void) = ^{
		NSWindow *win = (__bridge NSWindow *)windowPtr;
		if (win == nil) {
			return;
		}
		if ((win.styleMask & NSWindowStyleMaskFullScreen) != 0) {
			return;
		}
		NSView *cv = win.contentView;
		NSButton *closeBtn = [win standardWindowButton:NSWindowCloseButton];
		NSButton *zoomBtn = [win standardWindowButton:NSWindowZoomButton];
		if (cv == nil || closeBtn == nil || zoomBtn == nil) {
			return;
		}
		if (closeBtn.isHidden || zoomBtn.isHidden) {
			return;
		}
		NSRect cr = [closeBtn convertRect:closeBtn.bounds toView:cv];
		NSRect zr = [zoomBtn convertRect:zoomBtn.bounds toView:cv];
		CGFloat cvH = cv.bounds.size.height;
		if (cvH <= 0 || cr.size.width <= 0 || zr.size.width <= 0) {
			return;
		}

		CGFloat minX = fmin(NSMinX(cr), NSMinX(zr));
		CGFloat maxX = fmax(NSMaxX(cr), NSMaxX(zr));
		CGFloat topY = 0;
		CGFloat bottomY = 0;
		if (cv.isFlipped) {
			topY = fmin(NSMinY(cr), NSMinY(zr));
			bottomY = fmax(NSMaxY(cr), NSMaxY(zr));
		} else {
			topY = cvH - fmax(NSMaxY(cr), NSMaxY(zr));
			bottomY = cvH - fmin(NSMinY(cr), NSMinY(zr));
		}

		measured.left = minX;
		measured.top = topY;
		measured.right = maxX;
		measured.bottom = bottomY;
		measured.valid = 1;
	};

	if ([NSThread isMainThread]) {
		measure();
	} else {
		dispatch_sync(dispatch_get_main_queue(), measure);
	}
	return measured;
}
*/
import "C"

import "unsafe"

func readMacTrafficLightsRect(nativeWindow unsafe.Pointer) (macTrafficLightsRect, bool) {
	if nativeWindow == nil {
		return macTrafficLightsRect{}, false
	}
	res := C.myaawReadTrafficLights(nativeWindow)
	if res.valid == 0 {
		return macTrafficLightsRect{}, false
	}
	return macTrafficLightsRect{
		Left:   float64(res.left),
		Top:    float64(res.top),
		Right:  float64(res.right),
		Bottom: float64(res.bottom),
	}, true
}
