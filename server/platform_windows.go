package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

const (
	mediaName   = "fvb-media.exe"
	defaultPort = 8895
	defaultName = "fastvideo"
)

func dataFolder() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "FastVideoBrowser2") }

// computerName is the name of this PC in the local network, without ".local".
func computerName() string {
	name, _ := os.Hostname()
	return strings.ToLower(name)
}

func startSystem() *systemSampler {
	job, err := killChildrenOnExit()
	if err != nil {
		log.Printf("Media processes are not tied to this program: %v", err)
		job = 0
	}
	return startSystemSampler(job)
}
