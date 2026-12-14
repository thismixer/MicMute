package main

import "testing"

func TestPhysicalAndMouseKeys(t *testing.T) {
	for name, want := range map[string]int{"Backquote": 50, "Mouse3": 0x1003, "Mouse4": 0x1004, "Mouse5": 0x1005, "Mouse8": 0x1008} {
		k, m := nativeKey("Ctrl+Alt+" + name)
		if int(k) != want || int(m) != 6144 {
			t.Errorf("%s -> %d %d", name, k, m)
		}
	}
}
