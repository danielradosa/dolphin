package engine

import (
	"slices"
	"strconv"

	"golang.org/x/sys/windows"

	"dolphin/internal/config"
)

const (
	vkPlus     = 0xBB
	vkMinus    = 0xBD
	vkPadPlus  = 0x6B
	vkPadMinus = 0x6D
	vkF1       = 0x70
	shiftInVK  = 1 << 8
)

var (
	vkKeyScanW = user32.NewProc("VkKeyScanW")

	namedKeys = map[string]uintptr{
		"tab": vkTab, "enter": vkReturn, "space": 0x20, "left": 0x25, "up": vkUp, "right": 0x27, "down": vkDown,
		"end": 0x23, "home": 0x24, "pageup": 0x21, "pagedown": 0x22,
	}
	doneByEdge = map[keyPress]string{
		{key: 'F', control: true}: "find",
		{key: 'R', control: true}: "reload",
		{key: vkF1 + 4}:           "reload",
		{key: vkF1 + 2}:           "find_next",
	}
)

type keyPress struct {
	key            uintptr
	control, shift bool
}

func shortcutKeys(shortcuts []config.Shortcut) map[keyPress]string {
	actions := make(map[keyPress]string)
	for _, shortcut := range slices.Backward(shortcuts) {
		press := keyPress{control: slices.Contains(shortcut.Modifiers, "ctrl"), shift: slices.Contains(shortcut.Modifiers, "shift")}
		if slices.Contains(shortcut.Modifiers, "alt") {
			continue
		}
		switch shortcut.Key {
		case "plus":
			actions[press.with(vkPlus)], actions[press.with(vkPadPlus)] = shortcut.Action, shortcut.Action
		case "minus":
			actions[press.with(vkMinus)], actions[press.with(vkPadMinus)] = shortcut.Action, shortcut.Action
		default:
			if press = press.named(shortcut.Key); press.key != 0 {
				actions[press] = shortcut.Action
			}
		}
	}
	return actions
}

func (k keyPress) with(key uintptr) keyPress {
	k.key = key
	return k
}

func (k keyPress) named(name string) keyPress {
	if key, ok := namedKeys[name]; ok {
		return k.with(key)
	}
	if number, err := strconv.Atoi(name[1:]); err == nil && name[0] == 'f' {
		return k.with(vkF1 + uintptr(number) - 1)
	}
	units, err := windows.UTF16FromString(name)
	if err != nil {
		return k
	}
	found, _, _ := vkKeyScanW.Call(uintptr(units[0]))
	if code := int16(found); code != -1 {
		k.shift = k.shift || code&shiftInVK != 0
		return k.with(uintptr(code & 0xFF))
	}
	return k
}
