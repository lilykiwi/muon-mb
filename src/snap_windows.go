package main

// windows 11 only shows its tiling popup over a window that says "the mouse is on my
// maximise button". the webview covers ours and can't say that, so an invisible window
// sits on top of the button and says it instead. it has to take the hover and click too.

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	findWindowEx    = user32.NewProc("FindWindowExW")
	windowProcessID = user32.NewProc("GetWindowThreadProcessId")
	registerClass   = user32.NewProc("RegisterClassExW")
	createWindow    = user32.NewProc("CreateWindowExW")
	defWindowProc   = user32.NewProc("DefWindowProcW")
	callWindowProc  = user32.NewProc("CallWindowProcW")
	setWindowLong   = user32.NewProc("SetWindowLongPtrW")
	setWindowPos    = user32.NewProc("SetWindowPos")
	postMessage     = user32.NewProc("PostMessageW")
	trackMouse      = user32.NewProc("TrackMouseEvent")
	setLayered      = user32.NewProc("SetLayeredWindowAttributes")
	getCurrentPID   = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentProcessId")
)

const (
	wmPlace        = 0x8000 + 77 // ours: move the overlay, on the window's own thread
	wmNCHitTest    = 0x0084
	wmNCMouseMove  = 0x00A0
	wmNCDown       = 0x00A1
	wmNCUp         = 0x00A2
	wmNCDouble     = 0x00A3
	wmNCMouseLeave = 0x02A2
	htMaxButton    = 9
)

var snap struct {
	once           sync.Once
	app            *App
	parent, button uintptr
	oldProc        uintptr
	hovering       bool         // only touched by the window's thread
	x, y, w, h     atomic.Int32 // screen pixels inside the window
}

// SnapArea says where the maximise button is, the page calls it when the window changes size.
func (a *App) SnapArea(x, y, w, h int) {
	snap.once.Do(func() {
		snap.app = a
		snap.parent = mainWindow()
		if snap.parent != 0 { // listen in on the window, so the overlay is made on its thread
			snap.oldProc, _, _ = setWindowLong.Call(snap.parent, ^uintptr(3) /* GWLP_WNDPROC */, syscall.NewCallback(parentProc))
		}
	})
	snap.x.Store(int32(x))
	snap.y.Store(int32(y))
	snap.w.Store(int32(w))
	snap.h.Store(int32(h))
	if snap.parent != 0 {
		postMessage.Call(snap.parent, wmPlace, 0, 0)
	}
}

// mainWindow is this process's wails window.
func mainWindow() uintptr {
	class, _ := syscall.UTF16PtrFromString("wailsWindow")
	mine, _, _ := getCurrentPID.Call()
	var h uintptr
	for {
		h, _, _ = findWindowEx.Call(0, h, uintptr(unsafe.Pointer(class)), 0)
		if h == 0 {
			return 0
		}
		var pid uint32
		windowProcessID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if uintptr(pid) == mine {
			return h
		}
	}
}

func parentProc(h, msg, wp, lp uintptr) uintptr {
	if msg != wmPlace {
		r, _, _ := callWindowProc.Call(snap.oldProc, h, msg, wp, lp)
		return r
	}
	if snap.button == 0 {
		snap.button = makeButton(h)
	}
	// 0 = on top of the webview, 0x10 = don't take focus, 0x40 = show
	setWindowPos.Call(snap.button, 0, uintptr(snap.x.Load()), uintptr(snap.y.Load()),
		uintptr(snap.w.Load()), uintptr(snap.h.Load()), 0x10|0x40)
	return 0
}

func makeButton(parent uintptr) uintptr {
	name, _ := syscall.UTF16PtrFromString("muonSnapButton")
	class := struct {
		size, style                        uint32
		proc                               uintptr
		classExtra, windowExtra            int32
		instance, icon, cursor, background uintptr
		menu, name                         *uint16
		smallIcon                          uintptr
	}{proc: syscall.NewCallback(buttonProc), name: name} // no background, so it never paints
	class.size = uint32(unsafe.Sizeof(class))
	registerClass.Call(uintptr(unsafe.Pointer(&class)))
	// WS_EX_LAYERED, then WS_CHILD | WS_VISIBLE | WS_CLIPSIBLINGS
	h, _, _ := createWindow.Call(0x00080000, uintptr(unsafe.Pointer(name)), 0, 0x40000000|0x10000000|0x04000000,
		0, 0, 0, 0, parent, 0, 0, 0)
	// 1 out of 255 opaque: you can't see it, but the mouse can. without this it
	// leaves a hole where the button was
	setLayered.Call(h, 0, 1, 2 /* LWA_ALPHA */)
	return h
}

// the page lights the button up, since its own hover can't see the mouse here
func hover(on bool) {
	if snap.hovering != on {
		snap.hovering = on
		go runtime.EventsEmit(snap.app.ctx, "maxhover", on)
	}
}

func buttonProc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmNCHitTest:
		return htMaxButton
	case wmNCMouseMove:
		if !snap.hovering { // 2 = tell us when it leaves, 0x10 = it's a title bar button
			track := struct {
				size, flags uint32
				window      uintptr
				time        uint32
			}{flags: 2 | 0x10, window: h}
			track.size = uint32(unsafe.Sizeof(track))
			trackMouse.Call(uintptr(unsafe.Pointer(&track)))
			hover(true)
		}
	case wmNCMouseLeave:
		hover(false)
	case wmNCDown, wmNCDouble:
		return 0 // or windows draws an old style button over ours
	case wmNCUp:
		go runtime.WindowToggleMaximise(snap.app.ctx)
		return 0
	}
	r, _, _ := defWindowProc.Call(h, msg, wp, lp)
	return r
}
