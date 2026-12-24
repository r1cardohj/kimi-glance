// Package desktopwindow applies macOS desktop-widget window levels.
package desktopwindow

import "github.com/egoist/mygo"

// Controller configures a native window for desktop-widget mode.
//
//mygo:native
//mygo:mainthread
type Controller interface {
	// SetDesktopLevel places win above desktop icons and below normal windows.
	SetDesktopLevel(win *mygo.Window)
}
