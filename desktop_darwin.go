package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -fblocks
#cgo LDFLAGS: -framework AppKit -framework Carbon -framework WebKit -framework CoreAudio
#include <stdlib.h>
void mmRun(const char *html, int background);
void mmRender(const char *json, int h, int hm, int t, int tm);
void mmShow(void);
void mmExit(void);
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"unsafe"
)

func init() { runtime.LockOSThread() }

var current *service

// Virtual ANSI key codes are physical positions, independent of the text layout.
var keyCode = map[string]int{
	"A": 0, "S": 1, "D": 2, "F": 3, "H": 4, "G": 5, "Z": 6, "X": 7, "C": 8, "V": 9,
	"B": 11, "Q": 12, "W": 13, "E": 14, "R": 15, "Y": 16, "T": 17,
	"1": 18, "2": 19, "3": 20, "4": 21, "6": 22, "5": 23, "9": 25, "7": 26, "8": 28, "0": 29,
	"O": 31, "U": 32, "I": 34, "P": 35, "Enter": 36, "L": 37, "J": 38, "K": 40, "N": 45, "M": 46,
	"Backquote": 50, "Tab": 48,
	"Mouse3": 0x1003, "Mouse4": 0x1004, "Mouse5": 0x1005,
	"Mouse6": 0x1006, "Mouse7": 0x1007, "Mouse8": 0x1008, "Space": 49, "Backspace": 51,
	"F1": 122, "F2": 120, "F3": 99, "F4": 118, "F5": 96, "F6": 97, "F7": 98, "F8": 100,
	"F9": 101, "F10": 109, "F11": 103, "F12": 111, "F13": 105, "F14": 107, "F15": 113,
	"F16": 106, "F17": 64, "F18": 79, "F19": 80,
	"Left": 123, "Right": 124, "Down": 125, "Up": 126,
}

func nativeKey(combo string) (C.int, C.int) {
	var m int
	keys := strings.Split(combo, "+")
	for _, key := range keys[:len(keys)-1] {
		m |= map[string]int{"Super": 256, "Shift": 512, "Alt": 2048, "Ctrl": 4096}[key]
	}
	k, ok := keyCode[keys[len(keys)-1]]
	if !ok {
		return -1, 0
	}
	return C.int(k), C.int(m)
}

//export mmEvent
func mmEvent(raw *C.char) {
	var msg message
	if err := json.Unmarshal([]byte(C.GoString(raw)), &msg); err == nil {
		current.submit(msg)
	}
}

func renderMac(res response) {
	data, _ := json.Marshal(res)
	jsonStr := C.CString(string(data))
	defer C.free(unsafe.Pointer(jsonStr))
	h, hm := nativeKey(res.Config.Hold)
	t, tm := nativeKey(res.Config.Toggle)
	if res.Config.Double {
		t = -1
	}
	if res.Recording != "" {
		h = -1
		t = -1
	}
	C.mmRender(jsonStr, h, hm, t, tm)
}
func gui() error        { return runMac(false) }
func background() error { return runMac(true) }
func runMac(quiet bool) error {
	action := "show"
	var silent C.int
	if quiet {
		action = "snapshot"
		silent = 1
	}
	if _, ok, err := remote(message{Action: action}); err != nil || ok {
		return err
	}
	var err error
	current, err = startService()
	if err != nil {
		return err
	}
	current.render = renderMac
	current.show = func() { C.mmShow() }
	current.exit = func() { C.mmExit() }
	html := C.CString(document())
	defer C.free(unsafe.Pointer(html))
	go current.run()
	C.mmRun(html, silent)
	return nil
}
func panel() error { return fmt.Errorf("для строки меню запустите micmute gui") }
