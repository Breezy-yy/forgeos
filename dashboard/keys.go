package main

import (
	"fmt"
	"strings"
)

// keysyms maps friendly key names to X11 keysyms. Used by the dashboard's
// on-screen key buttons so browser-reserved shortcuts (Shift, F5, Shift+F5,
// etc.) can still be sent to the remote session.
var keysyms = map[string]uint32{
	"shift": 0xFFE1, "shift_l": 0xFFE1, "leftshift": 0xFFE1,
	"ctrl": 0xFFE3, "control": 0xFFE3, "ctrl_l": 0xFFE3, "leftctrl": 0xFFE3,
	"alt": 0xFFE9, "alt_l": 0xFFE9, "leftalt": 0xFFE9,
	"super": 0xFFEB, "win": 0xFFEB, "meta": 0xFFEB,
	"f1": 0xFFBE, "f2": 0xFFBF, "f3": 0xFFC0, "f4": 0xFFC1, "f5": 0xFFC2,
	"f6": 0xFFC3, "f7": 0xFFC4, "f8": 0xFFC5, "f9": 0xFFC6, "f10": 0xFFC7,
	"f11": 0xFFC8, "f12": 0xFFC9,
	"esc": 0xFF1B, "escape": 0xFF1B,
	"tab":   0xFF09,
	"enter": 0xFF0D, "return": 0xFF0D,
	"space":     0x0020,
	"backspace": 0xFF08,
	"delete":    0xFFFF, "del": 0xFFFF,
	"up": 0xFF52, "down": 0xFF54, "left": 0xFF51, "right": 0xFF53,
	"home": 0xFF50, "end": 0xFF57, "pageup": 0xFF55, "pagedown": 0xFF56,
}

// modifierKeysyms are treated as held modifiers when they precede the final key.
var modifierKeysyms = map[string]bool{
	"shift": true, "ctrl": true, "control": true, "alt": true,
	"super": true, "win": true, "meta": true,
}

// parseCombo turns a combo string like "shift+f5" (or a bare "shift") into an
// ordered RFB key-event sequence: modifiers down, main key down+up, modifiers up.
func parseCombo(combo string) ([]keyEvent, error) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(combo)), "+")
	var tokens []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := keysyms[p]; !ok {
			return nil, fmt.Errorf("unknown key %q", p)
		}
		tokens = append(tokens, p)
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("empty combo")
	}

	var events []keyEvent
	// A single token is a tap (down+up), even for a modifier.
	if len(tokens) == 1 {
		events = append(events, keyEvent{down: true, keysym: keysyms[tokens[0]]})
		events = append(events, keyEvent{down: false, keysym: keysyms[tokens[0]]})
		return events, nil
	}

	mods := tokens[:len(tokens)-1]
	main := tokens[len(tokens)-1]

	for _, m := range mods {
		if !modifierKeysyms[m] {
			return nil, fmt.Errorf("%q is not a modifier", m)
		}
		events = append(events, keyEvent{down: true, keysym: keysyms[m]})
	}
	events = append(events, keyEvent{down: true, keysym: keysyms[main]})
	events = append(events, keyEvent{down: false, keysym: keysyms[main]})
	for i := len(mods) - 1; i >= 0; i-- {
		events = append(events, keyEvent{down: false, keysym: keysyms[mods[i]]})
	}
	return events, nil
}
