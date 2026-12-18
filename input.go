package main

/*
#include <gtk/gtk.h>
*/
import "C"
import (
	"time"
	"strconv"
	"log/slog"
)

var (
	keyBuffer 	string
	chordTimer  *time.Timer
	statusDirty bool
)

func resetKeyBuffer() {
	keyBuffer = ""
	if chordTimer != nil {
		chordTimer.Stop()
		chordTimer = nil
	}
	if statusDirty && appWindow != nil {
		statusDirty = false
		appWindow.SetStatus("[NORMAL] ")
	}
}

func splitCountAndCmd(buf string) (int, string) {
	idx := 0
	for idx < len(buf) && buf[idx] >= '0' && buf[idx] <= '9' {
		idx++
	}
	if idx == 0 {
		return 1, buf
	}
	count, err := strconv.Atoi(buf[:idx])
	if err != nil || count <= 0 {
		count = 1
	}
	return count, buf[idx:]
}

func processNormalChord(buf string) (done bool, pending bool) {
	//slog.Info("PRESSED", "buf", buf)	// log for checking buffer
	count, cmd := splitCountAndCmd(buf)

	if cmd == "" || cmd == "g" || cmd == "z" || cmd == "c" || cmd == "y" {	// waiting
		return false, true
	}

	action, exists := appConfig.KeyBindings[cmd]
	if buf[0] == 'g' && buf[len(buf) - 1] >= '0' && buf[len(buf) - 1] <= '9' && appWindow != nil {
		count, err := strconv.Atoi(buf[1:])
		if err == nil && count <= len(appWindow.tabs) {
			appWindow.SwitchTab(count - 1)
		}
		return true, false
	}
	if !exists {
		slog.Warn("unknown or unbound key chord", "chord", buf)
		return true, false
	}

	switch action {
	case "scroll_down":
		appWindow.Scroll(0, count)
	case "scroll_up":
		appWindow.Scroll(0, -count)
	case "scroll_right":
		appWindow.Scroll(count, 0)
	case "scroll_left":
		appWindow.Scroll(-count, 0)
	case "scroll_top":
		appWindow.ScrollToTop()
	case "scroll_bottom":
		appWindow.ScrollToBottom()
	case "hints":
		StartHints(HintActionClick)
	case "hints_new_tab":
		StartHints(HintActionNewTab)
	case "hints_yank":
		StartHints(HintActionYank)
	case "soft_reload":
		hasPrefix := buf[0] >= '0' && buf[0] <= '9'
		if hasPrefix {
			if buf[0] == '0' {
				for i := range appWindow.tabs {
					appWindow.ReloadTab(i)
				}
			} else {
				appWindow.ReloadTab(count -1)
			}
		} else {
			appWindow.Reload()
		}
	case "hard_reload":
		hasPrefix := buf[0] >= '0' && buf[0] <= '9'
		if hasPrefix {
			if buf[0] == '0' {
				for i := range appWindow.tabs {
					appWindow.ReloadTabBypassCache(i)
				}
			} else {
				appWindow.ReloadTabBypassCache(count -1)
			}
		} else {
			appWindow.ReloadBypassCache()
		}
	case "history_back":
		appWindow.GoBack()
	case "history_forward":
		appWindow.GoForward()
	case "zoom_in":
		appWindow.ZoomIn()
	case "zoom_out":
		appWindow.ZoomOut()
	case "reset_zoom":
		appWindow.ResetZoom()
	case "tab_next":
		appWindow.NextTab()
	case "tab_prev":
		appWindow.PrevTab()
	case "tab_close":
		appWindow.CloseTab(appWindow.activeTab)
	case "clear_downloads":
		ClearDownloads()
	case "go":
		if appWindow != nil {
			currentMode = ModeCommand
			appWindow.SetStatus("[COMMAND] ")
			appWindow.OpenCommand(":open " + appWindow.CurrentUri())
		}
	case "gO":
		if appWindow != nil {
			currentMode = ModeCommand
			appWindow.SetStatus("[COMMAND] ")
			appWindow.OpenCommand(":open -t " + appWindow.CurrentUri())
		}
	case "search_next":
		appWindow.SearchNext()
	case "search_prev":
		appWindow.SearchPrev()
	case "yank":
		uri := appWindow.CurrentUri()
		appWindow.CopyToClipboard(uri)
		slog.Info("yanked", "uri", uri)
	default:
		slog.Warn("unknown key chord", "chord", buf)
	}
	return true, false
}

//export HandleKeyPress
func HandleKeyPress(keyval C.guint, state C.guint) C.gboolean {
	switch currentMode { // call to mode.go
		case 0:		// ModeNormal
		if keyval >= 0xffe1 && keyval <= 0xffee {	// ignore SHIFT_*, Contrlo_*
			return C.FALSE
		}
		if	keyval == 0xff1b {	// esc
			resetKeyBuffer()
			appWindow.ClearSearch()
			return C.FALSE
		}
		if keyBuffer == "" {
			switch keyval {
				case 105:	// i
					currentMode = ModeInsert
					appWindow.SetStatus("[INSERT] ")
					return C.TRUE
				case 118:	// v
					currentMode = ModeVisible
					appWindow.SetStatus("[VISIBLE] ")
					return C.TRUE
				case 111:	// o
					currentMode = ModeCommand
					appWindow.OpenCommand(":open ")
					appWindow.SetStatus("[COMMAND] ")
					return C.TRUE
				case 79:	// O
					currentMode = ModeCommand
					appWindow.OpenCommand(":open -t ")
					appWindow.SetStatus("[COMMAND] ")
					return C.TRUE
				case 59:	// ; (if u wanna use : then u should change 59->58)
					currentMode = ModeCommand
					appWindow.OpenCommand(":")
					appWindow.SetStatus("[COMMAND] ")
					return C.TRUE
				case 120: 	// x
					currentMode = ModePassthrough
					appWindow.SetStatus("[PASSTHROUGH]")
					return C.TRUE
				case 47:	// /
					currentMode = ModeCommand
					appWindow.OpenCommand("/")
					appWindow.SetStatus("[SEARCH] ")
					return C.TRUE
				case 63:	// ?
					currentMode = ModeCommand
					appWindow.OpenCommand("?")
					appWindow.SetStatus("[SEARCH] ")
					return C.TRUE
			}
			resetKeyBuffer()
		}
		if keyval >= 32 && keyval <= 126 {
			keyBuffer += string(rune(keyval))
			if chordTimer != nil {
				chordTimer.Stop()
			}

			done, pending := processNormalChord(keyBuffer)
			if done {
				resetKeyBuffer()
			} else if pending {
				statusDirty = true
				appWindow.SetStatus("[NORMAL] " + keyBuffer + " ")
				var t *time.Timer
				t = time.AfterFunc(time.Duration(appConfig.ChordTimeout) * time.Millisecond, func() {
					runOnUI(func() {
						if chordTimer == t {
							resetKeyBuffer()
						}
					})
				})
				chordTimer = t
			}
		}
		return C.TRUE
	case 4:		// ModeHints
		if keyval == 0xff1b {		// escape
			ExitHints()
		}
		if keyval == 105 {
			ExitHints()
			currentMode = ModeInsert
			appWindow.SetStatus("[INSERT] ")
			return C.TRUE
		}
		if keyval >= 32 && keyval <= 126 && keyval != 105 {
			ProcessHintKey(rune(keyval))
			return C.TRUE
		}
		return C.TRUE
	case 9:		// ModePassthrough
		if keyval == 65307 && state&C.guint(C.GDK_SHIFT_MASK) != 0 {	// escape + shift
			currentMode = ModeNormal
			appWindow.SetStatus("[NORMAL] ")
			return C.TRUE
		}
		return C.FALSE
	default:	// ModeInsert/ModeVisible/ModeCommand
		if keyval == 0xff1b {		// escape
			if currentMode == ModeCommand {
				appWindow.CloseCommand()
			}
			currentMode = ModeNormal
			appWindow.SetStatus("[NORMAL] ")
			return C.TRUE
		}
		return C.FALSE
	}
	return C.FALSE
}
