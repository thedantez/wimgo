package main

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include "callbacks.h"
*/
import "C"
import (
	"sync"
)

var (
	uiMu	sync.Mutex
	uiQueue	[]func()
)

func runOnUI(f func()) {
	uiMu.Lock()
	uiQueue = append(uiQueue, f)
	needWake := len(uiQueue) == 1	// queue was empty => nobody scheduled a drain yet
	uiMu.Unlock()
	if needWake {
		C.schedule_ui_queue()
	}
}

//export DrainUIQueue
func DrainUIQueue() {
	uiMu.Lock()
	q := uiQueue
	uiQueue = nil
	uiMu.Unlock()
	for _, f := range q {
		f()
	}
}
