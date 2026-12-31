package main

/*
#cgo LDFLAGS: -framework SystemConfiguration -framework CoreFoundation
#include <SystemConfiguration/SystemConfiguration.h>
static int localName(char *to, int size) {
	CFStringRef name = SCDynamicStoreCopyLocalHostName(NULL);
	if (!name) return 0;
	int ok = CFStringGetCString(name, to, size, kCFStringEncodingUTF8);
	CFRelease(name);
	return ok;
}
*/
import "C"

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Port and name differ from the Windows version by default, so a PC and a Mac can share in the same network.
const (
	mediaName   = "fvb-media"
	defaultPort = 8896
	defaultName = "fastvideo-mac"
)

// dataFolder: settings, log and lock file. FVB_DATA is for tests.
func dataFolder() string {
	if folder := os.Getenv("FVB_DATA"); folder != "" {
		return folder
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "FastVideo OMT LANshare")
}

// computerName is the name of this Mac in the local network (System Settings > Sharing), without ".local".
func computerName() string {
	var name [256]C.char
	if C.localName(&name[0], C.int(len(name))) == 0 {
		return ""
	}
	return strings.ToLower(C.GoString(&name[0]))
}

func startSystem() *systemSampler { return startSystemSampler() }

// hidden: programs started here never open a window on the Mac.
func hidden(*exec.Cmd) {}
