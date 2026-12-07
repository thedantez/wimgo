package main

/*
#include <gtk/gtk.h>
*/
import "C"
import (
	"os"
	"path/filepath"
	"strings"
	"log/slog"
	"strconv"
	"net"
	"net/url"
	"fmt"
)

var pendingProxyURI string

func HandleCmdEntry(raw string) {	// takes raw from cmdEntry from window.go & parse it
	raw = strings.TrimSpace(raw)

	if currentMode == ModeDownloadPath {
		if raw == "" {
			cancelDownload()
			return
		}

		pendingDownloadPath = raw
		checkDownloadPath()
		return
	}

	if currentMode == ModeDownloadConfirmDir {
		if strings.ToLower(raw) == "y" || strings.ToLower(raw) == "yes" {
			os.MkdirAll(filepath.Dir(pendingDownloadPath), 0755)
			checkDownloadFileOverwrite()
		} else {
			cancelDownload()
		}
		return
	}

	if currentMode == ModeDownloadConfirmOverwrite {
		if strings.ToLower(raw) == "y" || strings.ToLower(raw) == "yes" {
			startDownload()
		} else {
			cancelDownload()
		}
		return
	}

	if currentMode == ModeProxyExceptions {
		cleanExc := strings.ReplaceAll(raw, " ", "")
		applyProxyConfig(pendingProxyURI, cleanExc)
		pendingProxyURI = ""
		if appWindow != nil {
			appWindow.CloseCommand()
			currentMode = ModeNormal
			appWindow.SetStatus("[NORMAL] ")
		}
		return
	}

	if len(raw) == 0 { 		// if command not exists
		if appWindow != nil {
			appWindow.CloseCommand()
			currentMode = ModeNormal
			appWindow.SetStatus("[NORMAL] ")
		}
		return
	}

	if strings.HasPrefix(raw, "/") {
		query := strings.TrimPrefix(raw, "/")
		if query != "" && appWindow != nil {
			appWindow.Search(query, false)
		}
		if appWindow != nil {
			appWindow.CloseCommand()
			currentMode= ModeNormal
			appWindow.SetStatus("[NORMAL] ")
		}
		return
	}

	if strings.HasPrefix(raw, "?") {
		query := strings.TrimPrefix(raw, "?")
		if query != "" && appWindow != nil {
			appWindow.Search(query, true)
		}
		if appWindow != nil {
			appWindow.CloseCommand()
			currentMode= ModeNormal
			appWindow.SetStatus("[NORMAL] ")
		}
		return
	}

	if strings.HasPrefix(raw, ":") {		// if command exists
		cleanCmd := strings.TrimPrefix(raw, ":")
		//split by :command & flags & parametr (what to open, for example)
		parts := strings.Fields(cleanCmd)	// except :open -t duckduckgo.com
		if len(parts) == 0 { //	commands not found
			return
		}

		cmd := parts[0]
		args := parts[1:]
		ExecuteCommand(cmd, args)
	} else {
		appWindow.LoadURL(ParseUrl(raw))
	}

	if appWindow != nil && currentMode != ModeProxyExceptions {
		appWindow.CloseCommand()
		currentMode = ModeNormal
		appWindow.SetStatus("[NORMAL] ")
	}
}

func ExecuteCommand(cmd string, args []string) {
	slog.Info("handle command tooks command", "cmd", cmd, "args", args)
	switch cmd {
	case "q", "quit":
		slog.Info("executing quit command")
		//os.Exit(0)	// hard exit
		C.gtk_main_quit() 	// soft exit
	case "o", "open":
		if len(args) == 0 {
			slog.Warn("open command requires a url")
			return
		}

		inNewTab := false
		if args[0] == "-t" {
			inNewTab = true
			args = args[1:]
		}

		if len(args) == 0 {
			if inNewTab && appWindow != nil {
				appWindow.NewTab(appConfig.HomePage)
			}
			return
		}

		target := strings.Join(args, " ")
		if inNewTab {
			if appWindow != nil {
				appWindow.NewTab(ParseUrl(target))
			}
		} else {
			appWindow.LoadURL(ParseUrl(target))
		}
	case "r", "reload":
		if appWindow != nil {
			appWindow.Reload()
			slog.Info("reloading site...")
		}
	case "r!", "reload!":
		if appWindow != nil {
			appWindow.ReloadBypassCache()
			slog.Info("reloading site w/ bypass cache...")
		}
	case "b", "back":
		if appWindow != nil {
			appWindow.GoBack()
			slog.Info("go back history")
		}
	case "f", "forward":
		if appWindow != nil {
			appWindow.GoForward()
			slog.Info("go forward history")
		}
	case "tabnew", "t":
		target := appConfig.HomePage
		if len(args) > 0 {
			target = strings.Join(args, " ")
		}
		if appWindow != nil {
			appWindow.NewTab(target)
		}
	case "tabclose", "tc":
		if appWindow != nil {
			appWindow.CloseTab(appWindow.activeTab)
		}
	case "tabnext", "tn":
		if appWindow != nil {
			appWindow.NextTab()
		}
	case "tabprev", "tp":
		if appWindow != nil {
			appWindow.PrevTab()
		}
	case "history":
		if globalHistory != nil && appWindow != nil {
			appWindow.NewTab("wimgo://history")
		}
	case "print":
		if appWindow != nil {
			appWindow.Print()
		}
	case "set":
		if len(args) < 2 {
			slog.Warn("command set requires key & value")
			return
		}
		switch args[0] {
			case "scrollStep", "scrollstep", "scroll_step":
				if val, err := strconv.Atoi(args[1]); err == nil && val > 0 {
					appConfig.ScrollStep = val
					slog.Info("set config parameter", "param", "scrollStep", "val", val)
				}
			case "homePage", "homepage", "home_page":
				appConfig.HomePage = args[1]
				slog.Info("set config parameter", "param", "homePage", "val", args[1])
			case "searchEngine", "searchengine", "search_engine":
				appConfig.SearchEngine = args[1]
				slog.Info("set config parameter", "param", "searchEngine", "val", args[1])
			case "chordTimeout", "chordtimeout", "chord_timeout":
				if val, err := strconv.Atoi(args[1]); err == nil && val > 0 {
					appConfig.ChordTimeout = val
					slog.Info("set config parameter", "param", "chordTimeout", "val", val)
				} else {
					slog.Warn("invalid value for chordTimeout", "arg", args[1])
				}
			case "webgl", "webGL", "webGl":
				appConfig.WebGL = (args[1] == "true" || args[1] == "1" || args[1] == "on")
				if appWindow != nil {
					appWindow.SetWebGL(appConfig.WebGL)
				}
			case "proxy":
				validProxy, err := normalizeProxy(args[1])
				if err != nil {
					slog.Warn("invalid proxy address", "input", args[1], "err", err)
					return
				}
				if validProxy == "" {
					applyProxyConfig("", "")
					return
				}
				if len(args) >= 3 {
					exc := strings.Join(args[2:], "")
					applyProxyConfig(validProxy, exc)
				} else if appWindow == nil {
					applyProxyConfig(validProxy, "")
				} else {
					pendingProxyURI = validProxy
					currentMode = ModeProxyExceptions
					appWindow.SetStatus("[EXCEPTIONS] ")
					appWindow.OpenCommand("localhost,127.0.0.1")
				}
			default:
				slog.Info("unknown args for command set ", "value", args[0], "args", args[1])
		}
	case "bind":
		if len(args) < 2 {
			slog.Warn("bind command requires key & action (usage: bind <key> <action>)")
			return
		}
		key := args[0]
		action := args[1]

		if appConfig.KeyBindings == nil {
			appConfig.KeyBindings = make(map[string]string)
		}
		appConfig.KeyBindings[key] = action
		slog.Info("key bound successfully", "key", key, "action", action)
	case "unbind":
		if len(args) < 1 {
			slog.Warn("unbind command requires a key (usage: :unbind <key>)")
			return
		}
		key := args[0]
		delete(appConfig.KeyBindings, key)
		slog.Info("key unbound (disabled)", "key", key)
	case "bind-default", "reset-default":
		key := ""
		if len(args) > 0 {
			key = args[0]
		}
		ResetBinding(key)
	case "config-save":
		SaveConfig()
		slog.Info("config saved")
	case "config-load":
		LoadConfig()
		slog.Info("config loaded")
	case "view-source", "vs":
		if appWindow != nil {
			appWindow.ViewSource()
		}
	case "clear-downloads", "cd":
		ClearDownloads()
		slog.Info("downloads list cleared")
	case "stop":
		appWindow.StopLoading()
		slog.Info("stop loading")
	default:
		slog.Warn("unknown command", "cmd", cmd)
	}
}

func ParseUrl(rawURL string) string {
	slog.Info("opening url", "rawURL", rawURL)
	target := strings.TrimSpace(rawURL)
	if len(target) == 0 {
		return ""
	}

	if strings.HasPrefix(target, "wimgo://") && !strings.Contains(target, " ") && !strings.Contains(target, ".") && !strings.Contains(target, ",") {
		return target
	}

	if strings.HasPrefix(target, "file://") ||
	target == "~" || strings.HasPrefix(target, "~/") ||
	strings.HasPrefix(target, "./") ||
	strings.HasPrefix(target, "../") ||
	(strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//") && !strings.Contains(target, " "))	{
		return normalizeFileURI(target)
	}

	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		if strings.Contains(target, " ") {
			target = appConfig.SearchEngine + target
		} else {
			if strings.Contains(target, ".") && !strings.HasPrefix(target, ".") && !strings.HasSuffix(target, ".") {
				target = "https://" + target
			} else {
				target = appConfig.SearchEngine + target
			}
		}
	}

	slog.Info("navigatin to URL", "url", target)
	return target
}

func normalizeProxy(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "none" || raw == "off" || raw == "clear" {
		return "", nil
	}

	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" && scheme != "socks5" && scheme != "socks4" && scheme != "socks" {
		return "", fmt.Errorf("unsupported proxy scheme: %s", scheme)
	}

	host, port, err := net.SplitHostPort(u.Host)
	if err != nil || host == "" || port == "" {
		return "", fmt.Errorf("proxy must be in host:port format")
	}

	return raw, nil
}

func applyProxyConfig(proxyURI, exceptions string) {
	appConfig.Proxy = proxyURI
	appConfig.ProxyExceptions = exceptions

	if proxyURI == "" {
		os.Unsetenv("HTTP_PROXY")
		os.Unsetenv("HTTPS_PROXY")
		os.Unsetenv("NO_PROXY")
		slog.Info("proxy disabled")
	} else {
		os.Setenv("HTTP_PROXY", proxyURI)
		os.Setenv("HTTPS_PROXY", proxyURI)
		os.Setenv("NO_PROXY", exceptions)
		slog.Info("set config parametr", "param", "proxy", "val", proxyURI, "exceptions", exceptions)
	}

	if appWindow != nil {
		appWindow.SetProxy(proxyURI, exceptions)
	}
}

func normalizeFileURI(raw string) string {
	p := raw
	if strings.HasPrefix(p, "file://") {
		p = p[len("file://"):]
	}
	p = strings.ReplaceAll(p, "\\ ", " ")
	if decoded, err := url.PathUnescape(p); err == nil {
		p = decoded
	}

	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			p = home
		}
	} else if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[2:])
		}
	}

	if !filepath.IsAbs(p) {
		resolved := false
		if home, err := os.UserHomeDir(); err == nil {
			candidate := filepath.Join(home, p)
			if _, err := os.Stat(candidate); err == nil {
				p = candidate
				resolved = true
			}
		}
		if !resolved {
			if abs, err := filepath.Abs(p); err == nil {
				p = abs
			}
		}
	}

	if info, err := os.Stat(p); err == nil && info.IsDir() && !strings.HasSuffix(p, "/") {
		p = p + "/"
	}

	return "file://" + p
}
