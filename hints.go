package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include "callbacks.h"
*/
import "C"

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"unsafe"
)

//go:embed hints.js
var hintsJS string

type HintAction int

const (
	HintActionClick HintAction = iota
	HintActionNewTab
	HintActionYank
	HintActionDownload
)

type HintItem struct {
	ID      int    `json:"id"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Href    string `json:"href"`
	IsInput bool   `json:"isInput"`
	Key     string `json:"key"`
}

var (
	activeHints       []HintItem
	hintBuffer        string
	currentHintAction HintAction
)

const hintAlphabet = "asdfghjkl"

func generatePrefixFreeKeys(count int) []string {
	if count <= 0 {
		return nil
	}
	keys := []string{""}
	for len(keys) < count {
		base := keys[0]
		keys = keys[1:]
		for i := 0; i < len(hintAlphabet); i++ {
			keys = append(keys, base+string(hintAlphabet[i]))
		}
	}
	return keys[:count]
}

func StartHints(action HintAction) {
	if appWindow == nil {
		return
	}

	view := appWindow.ActiveWebView()
	if view == nil {
		return
	}

	activeHints = nil
	hintBuffer = ""
	currentHintAction = action
	currentMode = ModeHints

	switch action {
	case HintActionNewTab:
		appWindow.SetStatus("[HINTS:TAB] ")
	case HintActionYank:
		appWindow.SetStatus("[HINTS:YANK] ")
	default:
		appWindow.SetStatus("[HINTS] ")
	}

	cScript := C.CString(hintsJS)
	defer C.free(unsafe.Pointer(cScript))
	C.fetch_page_hints(view, cScript)
}

//export OnHintsFetched
func OnHintsFetched(cJSON *C.char) {
	if currentMode != ModeHints || appWindow == nil {
		return
	}

	rawJSON := C.GoString(cJSON)
	var items []HintItem
	if err := json.Unmarshal([]byte(rawJSON), &items); err != nil || len(items) == 0 {
		ExitHints()
		return
	}

	keys := generatePrefixFreeKeys(len(items))
	for i := range items {
		items[i].Key = keys[i]
	}
	activeHints = items

	payload, _ := json.Marshal(activeHints)
	appWindow.RunJS(fmt.Sprintf("window.__wimgoRenderHints && window.__wimgoRenderHints(%s);", string(payload)))
}

func ProcessHintKey(char rune) {
	if appWindow == nil || len(activeHints) == 0 {
		return
	}

	hintBuffer += string(char)
	prefixLabel := "[HINTS] "
	if currentHintAction == HintActionNewTab {
		prefixLabel = "[HINTS:TAB] "
	} else if currentHintAction == HintActionYank {
		prefixLabel = "[HINTS:YANK] "
	}
	appWindow.SetStatus(prefixLabel + hintBuffer + " ")

	var matched []HintItem
	for _, h := range activeHints {
		if strings.HasPrefix(h.Key, hintBuffer) {
			matched = append(matched, h)
		}
	}

	if len(matched) == 0 {
		ExitHints()
		return
	}

	if len(matched) == 1 && matched[0].Key == hintBuffer {
		target := matched[0]
		action := currentHintAction
		ExitHints()
		executeHintTarget(target, action)
		return
	}

	appWindow.RunJS(fmt.Sprintf("window.__wimgoFilterBadges && window.__wimgoFilterBadges('%s');", hintBuffer))
}

func executeHintTarget(target HintItem, action HintAction) {
	if appWindow == nil {
		return
	}

	switch action {
	case HintActionNewTab:
		if target.Href != "" {
			appWindow.NewTab(target.Href)
			return
		}
	case HintActionYank:
		if target.Href != "" {
			appWindow.CopyToClipboard(target.Href)
			return
		}
	}

	jsClick := fmt.Sprintf(`(function() {
		var el = document.querySelector('[data-wimgo-id="%d"]');
		if (el) {
			el.focus();
			el.click();
		}
	})();`, target.ID)
	appWindow.RunJS(jsClick)

	if target.IsInput {
		currentMode = ModeInsert
		appWindow.SetStatus("[INSERT] ")
	}
}

func ExitHints() {
	if appWindow != nil {
		appWindow.RunJS("window.__wimgoClearHints && window.__wimgoClearHints();")
		appWindow.SetStatus("[NORMAL] ")
	}
	hintBuffer = ""
	currentMode = ModeNormal
}
