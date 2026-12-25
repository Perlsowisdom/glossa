//go:build windows

package main

// The web browser window (ADR 0033): a plain Windows window holding two web views, the toolbar above and
// the web page below. Neither is a Wails view, so no web page can reach Glossa's commands, and the page's
// web view cannot send messages to the program at all.

import (
	_ "embed"
	"encoding/json"
	"log"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"

	"github.com/Perlsowisdom/glossa/internal/webaddr"
	"github.com/Perlsowisdom/glossa/internal/windowlink"
)

const hasBrowserWindow = true

//go:embed browserpages/toolbar.html
var toolbarPage string

//go:embed browserpages/start.html
var startPage string

const (
	toolbarHeight = 48 // at 96 dpi
	tickMillis    = 400

	wmDestroy  = 0x0002
	wmMove     = 0x0003
	wmSize     = 0x0005
	wmSetFocus = 0x0007
	wmClose    = 0x0010
	wmTimer    = 0x0113
	wmDpi      = 0x02E0

	wsOverlappedWindow = 0x00CF0000
	cwUseDefault       = 0x80000000
	swShow             = 5
	vkControl          = 0x11
)

var (
	browserUser32    = windows.NewLazySystemDLL("user32.dll")
	registerClassEx  = browserUser32.NewProc("RegisterClassExW")
	createWindowEx   = browserUser32.NewProc("CreateWindowExW")
	defWindowProc    = browserUser32.NewProc("DefWindowProcW")
	destroyWindow    = browserUser32.NewProc("DestroyWindow")
	postQuitMessage  = browserUser32.NewProc("PostQuitMessage")
	getMessage       = browserUser32.NewProc("GetMessageW")
	translateMessage = browserUser32.NewProc("TranslateMessage")
	dispatchMessage  = browserUser32.NewProc("DispatchMessageW")
	showWindow       = browserUser32.NewProc("ShowWindow")
	getClientRect    = browserUser32.NewProc("GetClientRect")
	setWindowPos     = browserUser32.NewProc("SetWindowPos")
	setTimer         = browserUser32.NewProc("SetTimer")
	loadCursor       = browserUser32.NewProc("LoadCursorW")
	loadIcon         = browserUser32.NewProc("LoadIconW")
	getDpiForWindow  = browserUser32.NewProc("GetDpiForWindow")
	setDpiAwareness  = browserUser32.NewProc("SetProcessDpiAwarenessContext")
	getKeyState      = browserUser32.NewProc("GetKeyState")
)

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background windows.Handle
	menuName, className                *uint16
	iconSm                             windows.Handle
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
}

type browserWindow struct {
	hwnd          uintptr
	toolbar, page *edge.Chromium
	view          *edge.ICoreWebView2 // the page's, known once it has shown something
	shown         string              // the address last put in the toolbar
	link          *windowlink.Link
	ticks         int
}

// runBrowserWindow is the whole of the browser's process. It ends when the main window does.
func runBrowserWindow(dataDir string) {
	runtime.LockOSThread() // a window and its web views belong to one thread
	link := windowlink.New(dataDir)
	if !link.MainAlive() {
		log.Print("the web browser needs the main Glossa window; open Glossa first")
		return
	}
	if setDpiAwareness.Find() == nil {
		setDpiAwareness.Call(^uintptr(3)) // per monitor, version 2
	}
	// 1 is S_FALSE: COM was already set up on this thread, which is fine.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		log.Printf("web browser: %v", err)
	}
	b := &browserWindow{link: link}
	if err := b.create(); err != nil {
		log.Fatal(err)
	}
	b.embed(filepath.Join(dataDir, "browser"))
	setTimer.Call(b.hwnd, 1, tickMillis, 0)
	var m winMsg
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (b *browserWindow) create() error {
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &instance); err != nil {
		return err
	}
	name := windows.StringToUTF16Ptr("GlossaBrowser")
	cursor, _, _ := loadCursor.Call(0, 32512)         // the arrow
	icon, _, _ := loadIcon.Call(uintptr(instance), 3) // the icon Wails builds into the program
	wc := wndClassEx{
		wndProc: syscall.NewCallback(b.proc), instance: instance, className: name,
		cursor: windows.Handle(cursor), icon: windows.Handle(icon), iconSm: windows.Handle(icon),
		background: 6, // the system window colour
	}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := registerClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return err
	}
	title := windows.StringToUTF16Ptr("Web · Glossa")
	hwnd, _, err := createWindowEx.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow, cwUseDefault, cwUseDefault, 1100, 780, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		return err
	}
	b.hwnd = hwnd
	showWindow.Call(hwnd, swShow)
	return nil
}

// embed creates the two web views. They keep their cookies and cache apart from Glossa's own.
func (b *browserWindow) embed(data string) {
	toolbar := edge.NewChromium()
	toolbar.DataPath = data
	toolbar.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	toolbar.MessageCallback = func(m string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		b.command(m)
	}
	toolbar.Embed(b.hwnd)
	b.toolbar = toolbar
	if err := toolbar.AllowExternalDrag(false); err != nil {
		log.Printf("web browser: %v", err)
	}

	page := edge.NewChromium()
	page.DataPath = data
	page.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny) // no camera, microphone or location
	page.NavigationCompletedCallback = func(v *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		b.view = v
		b.showAddress()
	}
	page.AcceleratorKeyCallback = b.key
	page.Embed(b.hwnd)
	// A web page has no way to talk to the program. This also keeps a page's message from ending the
	// process (the library exits on one that is not text).
	settings, err := page.GetSettings()
	if err == nil {
		err = settings.PutIsWebMessageEnabled(false)
	}
	if err != nil {
		log.Fatalf("web browser: %v", err)
	}
	b.page = page

	b.layout()
	toolbar.NavigateToString(toolbarPage)
	page.NavigateToString(startPage)
	page.Focus()
}

// command does what a toolbar button or the address bar asks.
func (b *browserWindow) command(m string) {
	if b.page == nil {
		return
	}
	switch {
	case strings.HasPrefix(m, "go:"):
		if u := webaddr.Resolve(strings.TrimPrefix(m, "go:")); u != "" {
			b.page.Navigate(u)
			b.page.Focus()
		}
	case m == "back":
		b.page.Eval("history.back()")
	case m == "forward":
		b.page.Eval("history.forward()")
	case m == "reload":
		b.page.Eval("location.reload()")
	case m == "home":
		b.page.NavigateToString(startPage)
	case m == "external":
		// Only web addresses are handed to the system.
		if u := b.address(); webaddr.IsWeb(u) {
			cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
			if err := cmd.Start(); err != nil {
				log.Printf("web browser: %v", err)
				return
			}
			go cmd.Wait()
		}
	}
}

// key handles Ctrl+L (to the address bar) and Ctrl+W (close) while the page has the keyboard.
func (b *browserWindow) key(k uint) bool {
	if state, _, _ := getKeyState.Call(vkControl); int16(state) >= 0 {
		return false
	}
	switch k {
	case 'L':
		b.toolbar.Focus()
		b.toolbar.Eval("edit()")
		return true
	case 'W':
		destroyWindow.Call(b.hwnd)
		return true
	}
	return false
}

// address is the page's address, or "" for the start page.
func (b *browserWindow) address() string {
	if b.view == nil {
		return ""
	}
	u, err := b.view.GetSource()
	if err != nil || !webaddr.IsWeb(u) {
		return ""
	}
	return u
}

// showAddress keeps the address bar in step with the page, including sites that change their address
// without loading a new document.
func (b *browserWindow) showAddress() {
	u := b.address()
	if u == b.shown || b.toolbar == nil {
		return
	}
	b.shown = u
	j, err := json.Marshal(u)
	if err != nil {
		return
	}
	b.toolbar.Eval("window.show && show(" + string(j) + ")")
}

// layout puts the toolbar at the top and the page under it.
func (b *browserWindow) layout() {
	if b.toolbar == nil || b.page == nil {
		return
	}
	var r edge.Rect
	getClientRect.Call(b.hwnd, uintptr(unsafe.Pointer(&r)))
	dpi := uintptr(96)
	if getDpiForWindow.Find() == nil {
		dpi, _, _ = getDpiForWindow.Call(b.hwnd)
	}
	top := r.Top + int32(toolbarHeight*dpi/96)
	b.toolbar.SetSize(edge.Rect{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: top})
	b.page.SetSize(edge.Rect{Left: r.Left, Top: top, Right: r.Right, Bottom: r.Bottom})
}

func (b *browserWindow) proc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSize:
		b.layout()
		return 0
	case wmDpi:
		r := *(**edge.Rect)(unsafe.Pointer(&lParam)) // Windows passes a rectangle here
		setWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x0014)
		return 0
	case wmMove:
		for _, c := range []*edge.Chromium{b.toolbar, b.page} {
			if c != nil {
				_ = c.NotifyParentWindowPositionChanged()
			}
		}
	case wmSetFocus:
		if b.page != nil {
			b.page.Focus()
		}
		return 0
	case wmTimer:
		b.showAddress()
		if b.ticks++; b.ticks%5 == 0 && !b.link.MainAlive() {
			destroyWindow.Call(hwnd)
		}
		return 0
	case wmClose:
		destroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		postQuitMessage.Call(0)
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, msg, wParam, lParam)
	return r
}
