package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0
#include <gtk/gtk.h>
#include <webkit/webkit.h>
*/
import "C"
import (
	"flag"
	"log/slog"
	"os"
	"path/filepath"
)

func main() {
	slog.Info("starting wimgo...")

	noCookies := flag.Bool("no-cookies", false, "run browser in ephemeral in-memory mode w/out saving cookies")
	cookiesDir := flag.String("cookies", "", "custom directory for cookies and website data")
	flag.Parse()
	LoadConfig()
	InitHistory()

	var dataDir, cacheDir string
	if !*noCookies {
		if *cookiesDir != "" {
			dataDir = *cookiesDir
			cacheDir = filepath.Join(*cookiesDir, "cache")
		} else {
			home, _ := os.UserHomeDir()
			dataDir = filepath.Join(home, ".local", "share", "wimgo")
			cacheDir = filepath.Join(home, ".cache", "wimgo")
		}
		_ = os.MkdirAll(dataDir, 0755)
		_ = os.MkdirAll(cacheDir, 0755)
	}
	startURL := ""
	if flag.NArg() > 0 && flag.Arg(0) != "" {
		startURL = ParseUrl(flag.Arg(0))
	}

	if startURL == "" {
		startURL = appConfig.HomePage
	}
	win := NewWindow(startURL, dataDir, cacheDir, *noCookies)
	win.Show()

	slog.Info("window opened, entering into main cycle GTK events")
}
