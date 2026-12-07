package main

// CGO & C-world

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include "callbacks.h"
*/
import "C" 	// import C-world

import ( 	// import Go's libs
	"log/slog"
	"fmt"
	"runtime"
	"strings"
	"unsafe"	// for c-world injections

	// for file://
	"os"
	"path/filepath"
	"github.com/gomarkdown/markdown"
	"github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
)

type BrowserWindow struct {
	window 			 *C.GtkWidget
	notebook		 *C.GtkNotebook
	tabBarLabel 	 *C.GtkWidget
	downloadBarLabel *C.GtkWidget
	statusLabel 	 *C.GtkWidget
	cmdEntry		 *C.GtkWidget
	infoLabel		 *C.GtkWidget
	tabs			 []*BrowserTab
	activeTab		 int
}

type BarItem struct {
	Prefix	string
	Title	string
	Suffix	string
}

// funcs for work w/ md files
func renderMarkdown(content []byte) string {
	extensions := parser.CommonExtensions | parser.AutoHeadingIDs
	p := parser.NewWithExtensions(extensions)
	doc := p.Parse(content)

	htmlFlags := html.CommonFlags | html.HrefTargetBlank
	opts := html.RendererOptions{Flags: htmlFlags}
	renderer := html.NewRenderer(opts)

	return string(markdown.Render(doc, renderer))
}

func (b *BrowserWindow) loadMarkdownFile(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	body := renderMarkdown(data)

	css := `
	body {
		background: #000;
		color: #e0e0e0;
		font-family: system-ui, sans-serif;
		font-size: 16px;
		line-height: 1.6;
		max-width: 800px;
		margin: 2rem auto;
		padding: 0 1rem;
	}
	a { color: #89b4fa; }
	pre {
		background: #1e1e2e;
		padding: 1rem;
		border-radius: 4px;
		overflow-x: auto;
	}
	code { font-family: monospace; }
	img { max-width: 100%; }
	`

	fullHTML := fmt.Sprintf(`<!DOCTYPE html>
	<html>
	<head><meta charset="utf-8"><style>%s</style></head>
	<body>%s</body>
	</html>`, css, body)

	b.LoadHTML(fullHTML, "file://" + filepath.Dir(path) + "/")
	b.UpdateTabBar()
	return true
}

// funcs for command :history
func (b *BrowserWindow) LoadHTML(htmlContent, baseURI string) {
	view := b.ActiveWebView()
	if view == nil {
		return
	}
	cHTML := C.CString(htmlContent)
	defer C.free(unsafe.Pointer(cHTML))
	cBase := C.CString(baseURI)
	defer C.free(unsafe.Pointer(cBase))

	C.webkit_web_view_load_html(view, cHTML, cBase)
}

func (b *BrowserWindow) RefreshHistoryTabs() {
	if globalHistory == nil {
		return
	}

	hasHistoryTab := false
	for _, tab := range b.tabs {
		if tab.uri == "wimgo://history" {
			hasHistoryTab = true
			break
		}
	}
	if !hasHistoryTab {
		return
	}

	rawRows := globalHistory.RenderHistoryRows()
	escapedJS := strings.ReplaceAll(rawRows, "\\", "\\\\")
	escapedJS = strings.ReplaceAll(escapedJS, "`", "\\`")
	escapedJS = strings.ReplaceAll(escapedJS, "${", "\\${")

	jsScript := fmt.Sprintf(`
	(function() {
		var list = document.getElementById("history-list");
		if (list) {
			list.innerHTML = %s;
		}
	})();`, "`"+escapedJS+"`")

	for _, tab := range b.tabs {
		if tab.uri == "wimgo://history" {
			cScript := C.CString(jsScript)
			C.webkit_web_view_run_javascript(tab.webView, cScript, nil, nil, nil)
			C.free(unsafe.Pointer(cScript))
		}
	}
}

// funcs for print
func (b *BrowserWindow) Print() {
	C.print_page(b.ActiveWebView())
}

// funcs for search in page
func (b *BrowserWindow) Search(query string, backwards bool) {
	view := b.ActiveWebView()
	if view == nil {
		return
	}
	cQuery := C.CString(query)
	defer C.free(unsafe.Pointer(cQuery))
	var cBack C.gboolean
	if backwards {
		cBack = 1
	}
	C.search_text(view, cQuery, cBack)
}

func (b *BrowserWindow) SearchNext() {
	if view := b.ActiveWebView(); view != nil {
		C.search_next(view)
	}
}

func (b *BrowserWindow) SearchPrev() {
	if view := b.ActiveWebView(); view != nil {
		C.search_prev(view)
	}
}

func (b *BrowserWindow) ClearSearch() {
	if view := b.ActiveWebView(); view != nil {
		C.search_clear(view)
	}
}

// func for get current uri (uses in command.go)
func (b *BrowserWindow) CurrentUri() string {
	cStr := C.webkit_web_view_get_uri(b.ActiveWebView())
	if cStr == nil {
		return ""
	}
	return C.GoString(cStr)
}

// funcs for manipulating tabs
func (b *BrowserWindow) ActiveWebView() *C.WebKitWebView {
	if b == nil || len(b.tabs) == 0 || b.activeTab < 0 || b.activeTab >= len(b.tabs) {
		return nil
	}
	return b.tabs[b.activeTab].webView
}

var tabCounter int

//export OpenNewTabFromC
func OpenNewTabFromC(cURI *C.char) {
	if appWindow != nil && cURI != nil {
		appWindow.NewTab(C.GoString(cURI))
	}
}

func (b *BrowserWindow) NewTab(url string) {
	tabCounter++

	webView := C.create_custom_webview()	// window for view web
	C.apply_webview_dark_mode((*C.WebKitWebView)(unsafe.Pointer(webView)))	// enabling dark scheme

	cSignalFailed := C.CString("load-failed")		// if web can't load
	defer C.free(unsafe.Pointer(cSignalFailed))
	C.g_signal_connect_data(
		C.gpointer(webView),
		(*C.gchar)(unsafe.Pointer(cSignalFailed)),
		C.GCallback(C.on_load_failed),
		nil, nil, 0,
	)

	cSignalChanged := C.CString("load-changed")		// if web loaded/changed
	defer C.free(unsafe.Pointer(cSignalChanged))
	C.g_signal_connect_data(	// connect w/ C-world
		C.gpointer(webView),
		(*C.gchar)(unsafe.Pointer(cSignalChanged)),
		C.GCallback(C.on_load_changed),
		nil, nil, 0,
	)

	cSignalCreate := C.CString("create")		// if web need to open new tab
	defer C.free(unsafe.Pointer(cSignalCreate))
	C.g_signal_connect_data(	// connect w/ C-world
		C.gpointer(webView),
		(*C.gchar)(unsafe.Pointer(cSignalCreate)),
		C.GCallback(C.on_create_webview),
		nil, nil, 0,
	)

	cSignalTitle := C.CString("notify::title")
	defer C.free(unsafe.Pointer(cSignalTitle))
	C.g_signal_connect_data(
		C.gpointer(webView),
		(*C.gchar)(unsafe.Pointer(cSignalTitle)),
		C.GCallback(C.on_notify_title),
		nil, nil, 0,
	)

	cSignalProgress := C.CString("notify::estimated-load-progress")		// editing status of loading page in infoLabel
	defer C.free(unsafe.Pointer(cSignalProgress))
	C.g_signal_connect_data(
		C.gpointer(webView),
		(*C.gchar)(unsafe.Pointer(cSignalProgress)),
		C.GCallback(C.on_notify_progress),
		nil, nil, 0,
	)

	tab := &BrowserTab{
		id:			tabCounter,
		webView:	webView,
		title:		"loading...",
		uri:		url,
		state:		TabLoading,
	}

	b.tabs = append(b.tabs, tab)

	C.gtk_notebook_append_page(
		b.notebook,
		(*C.GtkWidget)(unsafe.Pointer(webView)),
		nil,
	)

	C.gtk_widget_show((*C.GtkWidget)(unsafe.Pointer(webView)))

	newIndex := len(b.tabs) - 1
	b.SwitchTab(newIndex)

	if b.loadInternalPage(url) {
		return
	}

	cURL := C.CString(url)
	defer C.free(unsafe.Pointer(cURL))
	C.webkit_web_view_load_uri(webView, cURL)
}

//export UpdateTabState
func UpdateTabState(view *C.WebKitWebView, cTitle *C.char, isFinished C.int, isFailed C.int) {
	if appWindow == nil {
		return
	}

	for _, tab := range appWindow.tabs {
		if tab.webView == view {
			if cTitle != nil {
				tab.title = C.GoString(cTitle)
			}
			if isFailed == 1 {
				tab.state = TabFailed
			} else if isFinished == 1 {
				tab.state = TabLoaded
				if strings.HasPrefix(tab.uri, "wimgo://") {
					break
				}
				if globalHistory != nil && tab.uri != "" {
					globalHistory.AddEntry(tab.uri, tab.title)
					appWindow.RefreshHistoryTabs()
				}
			}
			break
		}
	}
	appWindow.UpdateTabBar()
}

func (b *BrowserWindow) SwitchTab(index int) {
	if index < 0 || index >= len(b.tabs) {
		return
	}
	b.activeTab = index
	C.gtk_notebook_set_current_page(
		b.notebook,
		C.gint(index),
	)
	b.UpdateTabBar()

	if view := b.ActiveWebView(); view != nil {
		cURI := C.webkit_web_view_get_uri(view)
		if cURI != nil {
			b.SetInfo(C.GoString(cURI))
		}
	}
}

func (b *BrowserWindow) CloseTab(index int) {
	if len(b.tabs) <= 1 {
		return
	}
	if index < 0 || index >= len(b.tabs) {
		index = b.activeTab
	}

	C.gtk_notebook_remove_page(b.notebook, C.gint(index))
	b.tabs = append(b.tabs[:index], b.tabs[index+1:]...)

	if b.activeTab >= len(b.tabs) {
		b.activeTab = len(b.tabs) - 1
	}
	b.SwitchTab(b.activeTab)
}

func (b *BrowserWindow) NextTab() {
	if len(b.tabs) <= 1 {
		return
	}
	next := (b.activeTab + 1) % len(b.tabs)
	b.SwitchTab(next)
}

func (b *BrowserWindow) PrevTab() {
	if len(b.tabs) <= 1 {
		return
	}
	prev := (b.activeTab - 1 + len(b.tabs)) % len(b.tabs)
	b.SwitchTab(prev)
}

// func for render bars: downloadBarLabel & tabBarLabel
func (b *BrowserWindow) renderBar(targetWidget *C.GtkWidget, items []BarItem, minToShow int) {
	if b == nil || targetWidget == nil {
		return
	}

	if len(items) < minToShow {
		cEmpty := C.CString("")
		C.schedule_label_update(targetWidget, cEmpty, 0)
		C.free(unsafe.Pointer(cEmpty))
		return
	}

	var cW, cH C.gint
	C.gtk_window_get_size((*C.GtkWindow)(unsafe.Pointer(b.window)), &cW, &cH)
	winWidth := int(cW)
	if winWidth <= 0 {
		winWidth = 1200
	}

	totalCols := (winWidth - 20) / 8
	if totalCols < 40 {
		totalCols = 40
	}

	slotWidth := totalCols / len(items)
	if slotWidth < 12 {
		slotWidth = 12
	}

	var barText string
	for _, it := range items {
		maxTitleLen := slotWidth - len(it.Prefix) - len(it.Suffix) - 1
		if maxTitleLen < 3 {
			maxTitleLen = 3
		}

		displayTitle := it.Title
		if len(displayTitle) > maxTitleLen {
			displayTitle = displayTitle[:maxTitleLen-2] + ".."
		}

		formatted := fmt.Sprintf("%s %s%s", it.Prefix, displayTitle, it.Suffix)
		if len(formatted) < slotWidth {
			formatted += strings.Repeat(" ", slotWidth - len(formatted))
		}
		barText += formatted
	}

	cText := C.CString(barText)
	C.schedule_label_update(targetWidget, cText, 1)
	defer C.free(unsafe.Pointer(cText))
}

func (b *BrowserWindow) UpdateDownloadBar() {
	if b == nil {
		return
	}
	dlMu.Lock()
	var items []BarItem
	idx := 1
	for _, d := range downloads {
		if d.State == DlFinished {
			continue
		}
		status := fmt.Sprintf(" %d%%]", d.Progress)
		if d.State == DlFailed {
			status = " !]"
		}
		items = append(items, BarItem{
			Prefix: fmt.Sprintf("[%d:", idx),
			Title:  d.Name,
			Suffix: status,
		})
		idx++
	}
	dlMu.Unlock()
	b.renderBar(b.downloadBarLabel, items, 1)
}

func (b *BrowserWindow) UpdateTabBar() {
	if b == nil {
		return
	}
	var items []BarItem
	for i, tab := range b.tabs {
		stateIcon := "-"
		if tab.state == TabLoaded {
			stateIcon = "o"
		} else if tab.state == TabFailed {
			stateIcon = "x"
		}
		ind := " "
		if i == b.activeTab {
			ind = "*"
		}
		items = append(items, BarItem{
			Prefix: fmt.Sprintf("[%d:%s", i+1, stateIcon),
			Title:  tab.title,
			Suffix: fmt.Sprintf("]%s", ind),
		})
	}
	b.renderBar(b.tabBarLabel, items, 2)
}

//export TriggerUpdateTabBar
func TriggerUpdateTabBar() {
	if appWindow != nil {
		appWindow.UpdateTabBar()
		appWindow.UpdateDownloadBar()
	}
}

//func for set webGL value
func (b *BrowserWindow) SetWebGL(flag bool) {
	if b == nil {
		return
	}

	view := b.ActiveWebView()
	if view == nil {
		return
	}

	var cFlag C.gboolean
	if flag {
		cFlag = 1
	}
	C.set_webview_webgl(b.ActiveWebView(), cFlag)
}

// func for hide cmdEntry
func (b *BrowserWindow) Show() {
	C.gtk_widget_show_all(b.window)
	C.gtk_widget_hide(b.cmdEntry)
	C.gtk_widget_hide(b.downloadBarLabel)
	C.gtk_main()
}


// func for reload sites
func markdownPathFromURI(uri string) (string, bool) {
	if !strings.HasPrefix(uri, "file://") {
		return "", false
	}
	path := strings.TrimPrefix(uri, "file://")
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown") {
		return path, true
	}
	return "", false
}

func (b *BrowserWindow) Reload() {		// like soft reload (use saved data from cache if it wasn't changed)
	if path, ok := markdownPathFromURI(b.CurrentUri()); ok {
		if b.loadMarkdownFile(path) {
			return
		}
	}
	C.webkit_web_view_reload(b.ActiveWebView())
}

func (b *BrowserWindow) ReloadBypassCache() {	// like hard reload (full reload site)
	if path, ok := markdownPathFromURI(b.CurrentUri()); ok {
		if b.loadMarkdownFile(path) {
			return
		}
	}
	C.webkit_web_view_reload_bypass_cache(b.ActiveWebView())
}

func (b *BrowserWindow) ReloadTab(index int) {
	if b != nil && index >= 0 && index < len(b.tabs) {
		C.webkit_web_view_reload(b.tabs[index].webView)
	}
}

func (b *BrowserWindow) ReloadTabBypassCache(index int) {
	if b != nil && index >= 0 && index < len(b.tabs) {
		C.webkit_web_view_reload_bypass_cache(b.tabs[index].webView)
	}
}

func (b *BrowserWindow) StopLoading() {
	C.webkit_web_view_stop_loading(b.ActiveWebView())
}


// func(-s) to scrolling
func (b *BrowserWindow) Scroll(deltaX, deltaY int) {
	scrollX := deltaX * appConfig.ScrollStep
	scrollY := deltaY * appConfig.ScrollStep

	// Этот скрипт сканирует видимую область экрана по сетке, находит реальный
	// скролл-контейнер (даже скрытый внутри Gemini) и сдвигает его.
	jsCode := fmt.Sprintf(`(function() {
		var dx = %d, dy = %d;

		function canScroll(el) {
			if (!el || el === document.body || el === document.documentElement) return false;
			var s = window.getComputedStyle(el);
			var overflowY = s.overflowY;
			var overflowX = s.overflowX;

			var hasScrollStyleY = overflowY === 'auto' || overflowY === 'scroll';
			var hasScrollStyleX = overflowX === 'auto' || overflowX === 'scroll';

			return (hasScrollStyleY && el.scrollHeight > el.clientHeight) ||
			       (hasScrollStyleX && el.scrollWidth > el.clientWidth);
		}

		function findScrollTarget() {
			var points = [
				{ x: window.innerWidth / 2, y: window.innerHeight / 2 },
				{ x: window.innerWidth / 2, y: window.innerHeight / 3 },
				{ x: window.innerWidth / 2, y: (window.innerHeight * 2) / 3 }
			];

			for (var p = 0; p < points.length; p++) {
				var elements = document.elementsFromPoint(points[p].x, points[p].y) || [];
				for (var i = 0; i < elements.length; i++) {
					var el = elements[i];
					while (el && el !== document.body && el !== document.documentElement) {
						if (canScroll(el)) {
							return el;
						}
						el = el.parentElement;
					}
				}
			}
			return window;
		}

		var target = findScrollTarget();
		target.scrollBy(dx, dy);
	})();`, scrollX, scrollY)

	jsScript := C.CString(jsCode)
	defer C.free(unsafe.Pointer(jsScript))

	C.webkit_web_view_run_javascript(
		b.ActiveWebView(),
		jsScript,
		nil, nil, nil)
}

func (b *BrowserWindow) ScrollToTop() {
	jsScript := C.CString("window.scrollTo(0, 0)")
	defer C.free(unsafe.Pointer(jsScript))
	C.webkit_web_view_run_javascript(
		b.ActiveWebView(),
		jsScript,
		nil, nil, nil)
}

func (b *BrowserWindow) ScrollToBottom() {
	jsScript := C.CString("window.scrollTo(0, document.body.scrollHeight)")
	defer C.free(unsafe.Pointer(jsScript))
	C.webkit_web_view_run_javascript(
		b.ActiveWebView(),
		jsScript,
		nil, nil, nil)
}


// funcs to change zoom
func (b *BrowserWindow) ZoomIn() {
	zoomLevel := C.webkit_web_view_get_zoom_level(b.ActiveWebView())
	C.webkit_web_view_set_zoom_level(b.ActiveWebView(), zoomLevel + 0.25)
}

func (b *BrowserWindow) ZoomOut() {
	zoomLevel := C.webkit_web_view_get_zoom_level(b.ActiveWebView())
	C.webkit_web_view_set_zoom_level(b.ActiveWebView(), zoomLevel - 0.25)
}

func (b *BrowserWindow) ResetZoom() {
	C.webkit_web_view_set_zoom_level(b.ActiveWebView(), 1)
}


// func for modify statusLabel by normal/insert/command/visual
func (b *BrowserWindow) SetStatus(text string) {
	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	C.gtk_label_set_text((*C.GtkLabel)(unsafe.Pointer(b.statusLabel)), cText)
}


// funcs for ModeCommand by cmdEntry
func (b *BrowserWindow) OpenCommand(prefix string) {
	cPrefix := C.CString(prefix)
	defer C.free(unsafe.Pointer(cPrefix))

	// setting cmdEntry
	C.gtk_widget_show(b.cmdEntry)	// make possible to see cmdEntry
	C.gtk_entry_set_text(
		(*C.GtkEntry)(unsafe.Pointer(b.cmdEntry)),
		cPrefix,
	)
	C.gtk_widget_grab_focus(b.cmdEntry)
	C.gtk_editable_set_position(
		(*C.GtkEditable)(unsafe.Pointer(b.cmdEntry)),
		-1,
	)
}

func (b *BrowserWindow) CloseCommand() {
	cEmpty := C.CString("")
	defer C.free(unsafe.Pointer(cEmpty))
	C.gtk_entry_set_text(
		(*C.GtkEntry)(unsafe.Pointer(b.cmdEntry)),
		cEmpty,
	)
	C.gtk_widget_hide(b.cmdEntry)
	C.gtk_widget_grab_focus(
		(*C.GtkWidget)(unsafe.Pointer(b.ActiveWebView())),
	)
}

func (b *BrowserWindow) GoBack() {
	can_go_back := C.webkit_web_view_can_go_back(b.ActiveWebView())
	if can_go_back != 0 {
		C.webkit_web_view_go_back(b.ActiveWebView())
		slog.Info("go back history")
	} else {
		slog.Info("can't go back history")
	}
}

func (b *BrowserWindow) GoForward() {
	can_go_forward := C.webkit_web_view_can_go_forward(b.ActiveWebView())
	if can_go_forward != 0 {
		C.webkit_web_view_go_forward(b.ActiveWebView())
		slog.Info("go forward history")
	} else {
		slog.Info("can't go forward history")
	}
}

//export HandleCmdActivate
func HandleCmdActivate(cText *C.char) {
	raw := C.GoString(cText)
	HandleCmdEntry(raw)
}

func (b *BrowserWindow) LoadURL(url string) {
	if path, ok := markdownPathFromURI(url); ok {
		if b.loadMarkdownFile(path) {
			return
		}
	}

	if b.loadInternalPage(url) { // open "wimgo://*" uri
		return
	}
	cURL := C.CString(url)
	defer C.free(unsafe.Pointer(cURL))
	C.webkit_web_view_load_uri(b.ActiveWebView(), cURL)
}

func (b *BrowserWindow) loadInternalPage(uri string) bool {
	if !strings.HasPrefix(uri, "wimgo://") {
		return false
	}

	slog.Info("[loadInternalPage] detected (before slicing)", "uri", uri)
	uri = uri[len("wimgo://"):]
	slog.Info("[loadInternalPage] detected (after slicing)", "uri", uri)
	var title, htmlContent string
	switch uri {
	case "history":
		if globalHistory == nil {
			return true
		}
		title = "history"
		htmlContent = globalHistory.RenderHistoryHTML()
	default:
		title = "not found"
		htmlContent = "<html><body style='background:#000;color:#fff;font-family:monospace;padding:20px;'>Unknown internal page: " + uri + "</body></html>"
	}

	if len(b.tabs) > 0 && b.activeTab >= 0 && b.activeTab < len(b.tabs) {
		current := b.tabs[b.activeTab]
		current.title = title
		current.uri = uri
		current.state = TabLoaded
		b.UpdateTabBar()
		b.SetInfo(uri)
	}

	b.LoadHTML(htmlContent, uri)
	return true
}

// func for yank
func (b *BrowserWindow) CopyToClipboard(text string) {
	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	C.copy_to_clipboard(cText)
}

// funcs for infoLabel
func (b *BrowserWindow) SetInfo(text string) {
	cText := C.CString(text)
	defer C.free(unsafe.Pointer(cText))
	C.gtk_label_set_text(
		(*C.GtkLabel)(unsafe.Pointer(b.infoLabel)),
		cText,
	)
}

//export UpdateLoadProgress
func UpdateLoadProgress(progress float64) {
	if appWindow == nil {
		return
	}

	view := appWindow.ActiveWebView()
	if view == nil {
		return
	}

	percent := int(progress * 100)
	cURI := C.webkit_web_view_get_uri(view)

	if percent == 100 {
		appWindow.SetInfo(C.GoString(cURI))
	} else {
		appWindow.SetInfo(fmt.Sprintf("%s [%d%%]", (C.GoString(cURI)), percent))
	}
}

// func for setting proxy
func (b *BrowserWindow) SetProxy(proxyURI, exceptions string) {
	cProxy := C.CString(proxyURI)
	defer C.free(unsafe.Pointer(cProxy))
	cExc := C.CString(exceptions)
	defer C.free(unsafe.Pointer(cExc))
	C.set_context_proxy(cProxy, cExc)
}

// func for start GTK
func init() {
	runtime.LockOSThread()
	//os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")	// off video render
}

// func for viewing source
func (b *BrowserWindow) ViewSource() {
	js := `(function() {
		var src = document.documentElement.outerHTML;
		document.open();
		document.write('<!DOCTYPE html><html><head><meta charset="utf-8"><style>body{background:#000;color:#e0e0e0;font-family:monospace;font-size:13px;padding:20px;white-space:pre-wrap;word-break:break-all;margin:0;}</style></head><body></body></html>');
		document.close();
		document.body.textContent = src;
	})();`
	b.RunJS(js)
}

// func for inject JS
func (b *BrowserWindow) RunJS(script string) {
	cScript := C.CString(script)
	defer C.free(unsafe.Pointer(cScript))
	C.webkit_web_view_run_javascript(
		b.ActiveWebView(),
		cScript,
		nil, nil, nil)
	}

	var appWindow *BrowserWindow	// global pointer for changes in window & ui

	func NewWindow(url, dataDir, cacheDir string, ephemeral bool) *BrowserWindow {
		slog.Info("starting creating window...")

		// main window GTK
		C.gtk_init(nil, nil)	// initializing GTK
		C.enable_dark_theme() 	// setting dark theme

		window := C.gtk_window_new(C.GTK_WINDOW_TOPLEVEL)	// creating window
		C.gtk_window_set_default_size((*C.GtkWindow)(unsafe.Pointer(window)), 1280, 720)

		notebook := (*C.GtkNotebook)(unsafe.Pointer(C.gtk_notebook_new()))	// creating list of tabs
		C.gtk_notebook_set_show_tabs(notebook, C.FALSE)
		C.gtk_notebook_set_show_border(notebook, C.FALSE)

		cEmptyBar := C.CString("")
		defer C.free(unsafe.Pointer(cEmptyBar))
		tabBarLabel := C.gtk_label_new(cEmptyBar)
		C.gtk_widget_set_halign((*C.GtkWidget)(unsafe.Pointer(tabBarLabel)), C.GTK_ALIGN_START)
		C.gtk_label_set_ellipsize((*C.GtkLabel)(unsafe.Pointer(tabBarLabel)), C.PANGO_ELLIPSIZE_END)
		C.gtk_widget_set_size_request((*C.GtkWidget)(unsafe.Pointer(tabBarLabel)), 10, -1)

	cEmptyDl := C.CString("")
	defer C.free(unsafe.Pointer(cEmptyDl))
	downloadBarLabel := C.gtk_label_new(cEmptyDl)
	C.gtk_widget_set_halign((*C.GtkWidget)(unsafe.Pointer(downloadBarLabel)), C.GTK_ALIGN_START)
	C.gtk_label_set_ellipsize((*C.GtkLabel)(unsafe.Pointer(downloadBarLabel)), C.PANGO_ELLIPSIZE_END)
	C.gtk_widget_set_size_request((*C.GtkWidget)(unsafe.Pointer(downloadBarLabel)), 10, -1)

	keyPress := C.CString("key-press-event")	// key press handler
	defer C.free(unsafe.Pointer(keyPress))
	C.g_signal_connect_data(	// connect w/ C-world
		C.gpointer(window),
		(*C.gchar)(unsafe.Pointer(keyPress)),
		C.GCallback(C.on_key_press),
		nil, nil, 0,
	)

	//cSignalSize := C.CString("check-resize")
	cSignalSize := C.CString("configure-event")
	defer C.free(unsafe.Pointer(cSignalSize))
	C.g_signal_connect_data(
		C.gpointer(window),
		(*C.gchar)(unsafe.Pointer(cSignalSize)),
		C.GCallback(C.on_window_resized),
		nil, nil, 0,
	)

	cTitle := C.CString("wimgo browser")	// title of window
	defer C.free(unsafe.Pointer(cTitle))
	C.gtk_window_set_title((*C.GtkWindow)(unsafe.Pointer(window)), cTitle)

	// engine: WebKit
	cData := C.CString(dataDir)
	defer C.free(unsafe.Pointer(cData))
	cCache := C.CString(cacheDir)
	defer C.free(unsafe.Pointer(cCache))
	var cEphemeral C.gboolean
	if ephemeral {
		cEphemeral = 1
	}
	C.init_global_context(cData, cCache, cEphemeral)

	cSignalDestroy := C.CString("destroy")	// destroy when window was closed
	defer C.free(unsafe.Pointer(cSignalDestroy))
	C.g_signal_connect_data(	// connect w/ C-world
		C.gpointer(window),
		(*C.gchar)(unsafe.Pointer(cSignalDestroy)),
		C.GCallback(C.gtk_main_quit),
		nil, nil, 0,
	)

	// creating bottom (status, command) bar, infolabel
	cStatus := C.CString("[NORMAL] ")
	defer C.free(unsafe.Pointer(cStatus))
	statusLabel := C.gtk_label_new(cStatus)
	C.gtk_widget_set_halign((*C.GtkWidget)(unsafe.Pointer(statusLabel)), C.GTK_ALIGN_START)

	cmdEntry := C.gtk_entry_new()
	C.gtk_widget_hide(cmdEntry)		// hide cmdEntry
	C.gtk_entry_set_has_frame(		// edit cmdEntry's frame
		(*C.GtkEntry)(unsafe.Pointer(cmdEntry)),
		0,
	)

	cSignalActivate := C.CString("activate")	// handler cmdEntry for entering commands
	defer C.free(unsafe.Pointer(cSignalActivate))
	C.g_signal_connect_data(
		C.gpointer(cmdEntry),
		(*C.gchar)(unsafe.Pointer(cSignalActivate)),
		C.GCallback(C.on_cmd_activate),
		nil, nil, 0,
	)

	cURLText := C.CString(url)
	defer C.free(unsafe.Pointer(cURLText))
	infoLabel := C.gtk_label_new(cURLText)
	C.gtk_label_set_ellipsize(
		(*C.GtkLabel)(unsafe.Pointer(infoLabel)),
		C.PANGO_ELLIPSIZE_END,
	)
	C.gtk_label_set_max_width_chars(
		(*C.GtkLabel)(unsafe.Pointer(infoLabel)),
		65,
	)
	C.gtk_label_set_single_line_mode(	// single mode for label
		(*C.GtkLabel)(unsafe.Pointer(infoLabel)),
		C.TRUE,
	)

	// style by CSS
	cssData := `
		window, box {
			background-color: #000000;
		}
		entry, label {
			border: none;
			box-shadow: none;
			background: transparent;
			font-family: monospace;
			font-size: 13px;
			min-height: 0px;
			margin: 0px;
			padding: 2px 4px;
		}
		#bottom-bar {
			color: #ffffff;
			background-color: #000000;
			border-top: 1px solid #313244;
			padding: 2px 4px;
		}
		#bottom-bar label {
			color: #ffffff;
			font-family: monospace;
			font-size: 13px;
			padding: 0 4px;
		}
		#bottom-bar entry {
			background: transparent;
			color: #ffffff;
			font-family: monospace;
			font-size: 13px;
			border: none;
			box-shadow: none;
			padding: 0;
			margin: 0;
		}
	`
	cCSSData := C.CString(cssData)
	defer C.free(unsafe.Pointer(cCSSData))

	cssProvider := C.gtk_css_provider_new()
	C.gtk_css_provider_load_from_data(
		cssProvider,
		cCSSData,
		-1,
		nil,
	)

	screen := C.gdk_screen_get_default()
	C.gtk_style_context_add_provider_for_screen(
		screen,
		(*C.GtkStyleProvider)(unsafe.Pointer(cssProvider)),
		C.GTK_STYLE_PROVIDER_PRIORITY_APPLICATION,
	)
	C.g_object_unref(C.gpointer(cssProvider))


	// packing
	mainbox := C.gtk_box_new(C.GTK_ORIENTATION_VERTICAL, 0)		// main box
	bottombox := C.gtk_box_new(C.GTK_ORIENTATION_HORIZONTAL, 6)		// bottom box w/ status,url,
	cBottomBarID := C.CString("bottom-bar")
	defer C.free(unsafe.Pointer(cBottomBarID))
	C.gtk_widget_set_name(
		(*C.GtkWidget)(unsafe.Pointer(bottombox)),
		cBottomBarID,
	)

	C.gtk_container_add(
		(*C.GtkContainer)(unsafe.Pointer(window)),	// packing main box to window
		(*C.GtkWidget)(unsafe.Pointer(mainbox)),
	)

	C.gtk_box_pack_start(	// packing label w/ downloads to mainbox
		(*C.GtkBox)(unsafe.Pointer(mainbox)),
		(*C.GtkWidget)(unsafe.Pointer(downloadBarLabel)),
		0,	// expand = false
		0,	// fill = false
		0,	// padding = 0
	)

	C.gtk_box_pack_start(	// packing notebook to mainbox like web view
		(*C.GtkBox)(unsafe.Pointer(mainbox)),
		(*C.GtkWidget)(unsafe.Pointer(notebook)),
		1,	// expand = true
		1,	// fill = true
		0,	// padding = 0
	)

	C.gtk_box_pack_start(	// packing label w/ tabs to mainbox
		(*C.GtkBox)(unsafe.Pointer(mainbox)),
		(*C.GtkWidget)(unsafe.Pointer(tabBarLabel)),
		0,	// expand = false
		0,	// fill = false
		0,	// padding = 0
	)

	C.gtk_box_pack_start(	// packing statusLabel to bottom box
		(*C.GtkBox)(unsafe.Pointer(bottombox)),
		(*C.GtkWidget)(unsafe.Pointer(statusLabel)),
		0,	// expand = false
		0,	// fill = false
		0,	// padding = 0
	)

	C.gtk_box_pack_start(	// packing cmdEntry input area to bottom box
		(*C.GtkBox)(unsafe.Pointer(bottombox)),
		(*C.GtkWidget)(unsafe.Pointer(cmdEntry)),
		1,	// expand = true
		1,	// fill = true
		0,	// padding = 0
	)

	C.gtk_box_pack_end(		// packing infoLabel to bottom box
		(*C.GtkBox)(unsafe.Pointer(bottombox)),
		(*C.GtkWidget)(unsafe.Pointer(infoLabel)),
		0,	// expand = false
		0,	// fill = false
		4,	// padding = 4
	)

	C.gtk_box_pack_end(		// packing bottombox to main box
		(*C.GtkBox)(unsafe.Pointer(mainbox)),
		(*C.GtkWidget)(unsafe.Pointer(bottombox)),
		0,	// expand = false
		0,	// fill = false
		0,	// padding = 0
	)

	// creating appWindow global variable & pack all
	appWindow = &BrowserWindow{		// modify appWindow variable for return & save changes in global level
		window: 			window,
		notebook:			notebook,
		tabBarLabel:		(*C.GtkWidget)(unsafe.Pointer(tabBarLabel)),
		downloadBarLabel:	(*C.GtkWidget)(unsafe.Pointer(downloadBarLabel)),
		statusLabel: 		(*C.GtkWidget)(unsafe.Pointer(statusLabel)),
		cmdEntry:			(*C.GtkWidget)(unsafe.Pointer(cmdEntry)),
		infoLabel: 			(*C.GtkWidget)(unsafe.Pointer(infoLabel)),
		activeTab:			0,
	}
	appWindow.NewTab(url)
	appWindow.SetWebGL(appConfig.WebGL)
	if appConfig.Proxy != "" {
		appWindow.SetProxy(appConfig.Proxy, appConfig.ProxyExceptions)
	}
	return appWindow
}
