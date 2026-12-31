package main

// macOS firewall: it works per program, not per port. Signed programs are allowed unless the user blocks them.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const firewallTool = "/usr/libexec/ApplicationFirewall/socketfilterfw"

var firewallCache struct {
	sync.Mutex
	at                       time.Time
	enabled, blockAll, block bool
}

func firewallAnswer(arguments ...string) string {
	out, _ := exec.Command(firewallTool, arguments...).Output()
	return strings.ToLower(string(out))
}

// firewallState is the line of the setup page. The tool is asked every 10 s at most.
func firewallState(port int) (bool, string) {
	c := &firewallCache
	c.Lock()
	defer c.Unlock()
	if time.Since(c.at) > 10*time.Second {
		c.enabled = strings.Contains(firewallAnswer("--getglobalstate"), "enabled")
		c.blockAll, c.block = false, false
		if c.enabled {
			c.blockAll = strings.Contains(firewallAnswer("--getblockall"), "enabled")
			program, _ := os.Executable()
			if app := filepath.Dir(filepath.Dir(filepath.Dir(program))); strings.HasSuffix(app, ".app") {
				program = app
			}
			answer := firewallAnswer("--getappblocked", program)
			c.block = strings.Contains(answer, "block") && !strings.Contains(answer, "permitted") && !strings.Contains(answer, "allow")
		}
		c.at = time.Now()
	}
	switch {
	case !c.enabled:
		return true, fmt.Sprintf("Firewall is off: port %d is open", port)
	case c.blockAll:
		return false, "Firewall blocks all incoming connections"
	case c.block:
		return false, "Firewall blocks FastVideo OMT LANshare"
	}
	return true, "Firewall allows FastVideo OMT LANshare"
}

// openFirewall shows the settings page; whoever sits at the Mac decides.
func openFirewall(int) (string, error) {
	return "", exec.Command("open", "x-apple.systempreferences:com.apple.Network-Settings.extension?Firewall").Run()
}
