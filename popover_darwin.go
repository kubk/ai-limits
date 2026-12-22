package main

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// snapResizes has the popover take a new height at once. AppKit would
// animate it, and MyGo's surface is stretched over the sizes on the way,
// so that the content jitters between the limits and the settings.
//
// MyGo gives no access to its NSPopover, only to the window it shows in,
// so this goes through that window's private _popover, and leaves the
// animation on where a macOS release has none.
func snapResizes(w *mygo.Window) {
	win := objc.ID(w.NativeHandle())
	popover := objc.RegisterName("_popover")
	if objc.Send[bool](win, objc.RegisterName("respondsToSelector:"), popover) {
		win.Send(popover).Send(objc.RegisterName("setAnimates:"), false)
	}
}
