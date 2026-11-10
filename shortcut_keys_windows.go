//go:build windows

package main

import (
	"syscall"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/keymap"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	getAsyncKeyState = user32.NewProc("GetAsyncKeyState")
)

func asyncKeyDown(vk uintptr) bool {
	r, _, _ := getAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

// platformShortcutHeld reports whether the key and the modifiers of b are
// down, so a held shortcut can keep stepping after the window has seen it.
func platformShortcutHeld(b keymap.Binding) bool {
	vk, ok := virtualKey(b.Key)
	if !ok || !asyncKeyDown(vk) {
		return false
	}
	if b.Cmd && !asyncKeyDown(0x11) { // VK_CONTROL
		return false
	}
	if b.Mods&ui.Shift != 0 && !asyncKeyDown(0x10) {
		return false
	}
	if b.Mods&ui.Alt != 0 && !asyncKeyDown(0x12) { // VK_MENU
		return false
	}
	if b.Mods&ui.Ctrl != 0 && !asyncKeyDown(0x11) {
		return false
	}
	if b.Mods&ui.Super != 0 && !asyncKeyDown(0x5B) && !asyncKeyDown(0x5C) {
		return false
	}
	return true
}

func virtualKey(k ui.Key) (uintptr, bool) {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return uintptr('A') + uintptr(k-ui.KeyA), true
	case k >= ui.Key0 && k <= ui.Key9:
		return uintptr('0') + uintptr(k-ui.Key0), true
	case k >= ui.KeyF1 && k <= ui.KeyF12:
		return 0x70 + uintptr(k-ui.KeyF1), true
	}
	switch k {
	case ui.KeyEnter:
		return 0x0D, true
	case ui.KeyEscape:
		return 0x1B, true
	case ui.KeyBackspace:
		return 0x08, true
	case ui.KeyTab:
		return 0x09, true
	case ui.KeySpace:
		return 0x20, true
	case ui.KeyDelete:
		return 0x2E, true
	case ui.KeyInsert:
		return 0x2D, true
	case ui.KeyHome:
		return 0x24, true
	case ui.KeyEnd:
		return 0x23, true
	case ui.KeyPageUp:
		return 0x21, true
	case ui.KeyPageDown:
		return 0x22, true
	case ui.KeyLeft:
		return 0x25, true
	case ui.KeyUp:
		return 0x26, true
	case ui.KeyRight:
		return 0x27, true
	case ui.KeyDown:
		return 0x28, true
	case ui.KeyMinus:
		return 0xBD, true
	case ui.KeyEqual:
		return 0xBB, true
	case ui.KeyComma:
		return 0xBC, true
	case ui.KeyPeriod:
		return 0xBE, true
	case ui.KeySlash:
		return 0xBF, true
	case ui.KeySemicolon:
		return 0xBA, true
	case ui.KeyQuote:
		return 0xDE, true
	case ui.KeyBracketLeft:
		return 0xDB, true
	case ui.KeyBracketRight:
		return 0xDD, true
	case ui.KeyBackslash:
		return 0xDC, true
	case ui.KeyBackquote:
		return 0xC0, true
	default:
		return 0, false
	}
}
