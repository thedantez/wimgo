package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include <webkit/webkit.h>
*/
import "C"

type TabState int

const (
	TabLoading TabState = iota
	TabLoaded
	TabFailed
)

type BrowserTab struct {
	id       int
	webView  *C.WebKitWebView
	title    string
	uri      string
	state    TabState
	progress int
}
