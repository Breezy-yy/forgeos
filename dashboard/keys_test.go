package main

import "testing"

func TestParseComboSingleModifier(t *testing.T) {
	events, err := parseCombo("shift")
	if err != nil {
		t.Fatalf("parseCombo: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("len=%d want 2", len(events))
	}
	if !events[0].down || events[0].keysym != 0xFFE1 {
		t.Fatalf("down event wrong: %+v", events[0])
	}
	if events[1].down || events[1].keysym != 0xFFE1 {
		t.Fatalf("up event wrong: %+v", events[1])
	}
}

func TestParseComboModifierKey(t *testing.T) {
	events, err := parseCombo("Shift+F5")
	if err != nil {
		t.Fatalf("parseCombo: %v", err)
	}
	// shift down, f5 down, f5 up, shift up
	want := []keyEvent{
		{down: true, keysym: 0xFFE1},
		{down: true, keysym: 0xFFC2},
		{down: false, keysym: 0xFFC2},
		{down: false, keysym: 0xFFE1},
	}
	if len(events) != len(want) {
		t.Fatalf("len=%d want %d", len(events), len(want))
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("event[%d]=%+v want %+v", i, events[i], want[i])
		}
	}
}

func TestParseComboErrors(t *testing.T) {
	for _, c := range []string{"", "   ", "zzz", "f5+shift"} {
		if _, err := parseCombo(c); err == nil {
			t.Fatalf("parseCombo(%q) expected error", c)
		}
	}
}
