//go:build !windows

package main

import "github.com/elianiva/meiro/internal/keymap"

// platformShortcutHeld reports whether binding is still down. This platform
// has no key-state query, so a held shortcut repeats only when the
// operating system repeats the key into the window.
func platformShortcutHeld(keymap.Binding) bool { return false }
