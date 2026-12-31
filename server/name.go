package main

import "regexp"

// The program's own name in the local network: <name>.local (mdns_windows.go, mdns_darwin.go).
var validName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)
