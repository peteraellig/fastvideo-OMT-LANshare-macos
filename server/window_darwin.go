// The program window: the setup page in a WKWebView. Closing it ends the program; the media processes end with it
// because their standard input closes.
package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdlib.h>
void lanRun(const char *url, const char *title, const char *version, const char *script, int invisible, int height);
void lanAlert(const char *title, const char *text);
void lanActivate(int pid);
void lanUpdate(const char *version, const char *page, const char *settings, int atStart);
*/
import "C"

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

const windowTitle = "FastVideo OMT LANshare"

func init() { runtime.LockOSThread() } // the window belongs to the main thread

var lockFile *os.File // held until the program ends

// alreadyOpen brings the window of a running program to the front instead of starting a second one.
func alreadyOpen() bool {
	data := dataFolder()
	if os.MkdirAll(data, 0o755) != nil {
		return false
	}
	file, err := os.OpenFile(filepath.Join(data, "running.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return false
	}
	if unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB) == nil {
		file.Truncate(0)
		fmt.Fprint(file, os.Getpid())
		lockFile = file
		return false
	}
	content, _ := os.ReadFile(file.Name())
	file.Close()
	if pid, err := strconv.Atoi(strings.TrimSpace(string(content))); err == nil {
		C.lanActivate(C.int(pid))
	}
	return true
}

func messageBox(text string) {
	title, body := C.CString(windowTitle), C.CString(text)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(body))
	C.lanAlert(title, body)
}

//export goStopped
func goStopped() { log.Print("Stopped.") }

//export goTestResult
func goTestResult(text *C.char) { fmt.Fprintln(os.Stderr, "TEST "+C.GoString(text)) }

// showProgram returns when the user closes the program (quitting from the menu ends it directly).
// For tests: FVB_TEST_BACK=1 keeps the window invisible, FVB_TEST_JS is a script run in the page.
func showProgram(port int, data string) {
	settings := C.CString(filepath.Join(data, "update.json")) // kept: the window uses it later
	startUpdates(func(newer, page string, atStart bool) {
		v, p := C.CString(newer), C.CString(page)
		defer C.free(unsafe.Pointer(v))
		defer C.free(unsafe.Pointer(p))
		start := C.int(0)
		if atStart {
			start = 1
		}
		C.lanUpdate(v, p, settings, start)
	})
	url, title, number := C.CString(fmt.Sprintf("http://localhost:%d/setup", port)), C.CString(windowTitle), C.CString(version)
	defer C.free(unsafe.Pointer(url))
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(number))
	var script *C.char
	if data, err := os.ReadFile(os.Getenv("FVB_TEST_JS")); err == nil {
		script = C.CString(string(data))
	}
	invisible := C.int(0)
	if os.Getenv("FVB_TEST_BACK") != "" {
		invisible = 1
	}
	// The page without scrolling: one more line for every network address after the first.
	height := 762 + 31*max(0, len(localAddresses())-1)
	C.lanRun(url, title, number, script, invisible, C.int(height))
}
