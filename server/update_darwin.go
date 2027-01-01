// A newer version: omt-lanshare-macos-version.json on fastvideo.ch, a file of the Mac version alone (Windows has its own). It is read
// shortly after the start and once a day. A floating window (update_window.h) announces it, at the start and from the menu; its button
// opens the page with the new version in the browser. Nothing is loaded by itself. Only for the program with its own window: as part of
// FastVideo IO-SDI-OMT that program has the update.
package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	updateFile  = "https://fastvideo.ch/updates/omt-lanshare-macos-version.json"
	updatePages = "https://github.com/peteraellig/" // another address is not opened
)

var versionForm = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,5}){3}$`)

type updates struct {
	mu            sync.Mutex
	version, page string
}

// startUpdates hands over every answer, version is empty without a newer one; atStart marks the first.
func startUpdates(found func(version, page string, atStart bool)) *updates {
	u := &updates{}
	file := updateFile
	if test := os.Getenv("FVB_UPDATE_TEST"); strings.HasPrefix(test, "http://127.0.0.1:") { // tests with a local web server
		file = test
	}
	go func() {
		first := true
		for time.Sleep(5 * time.Second); ; time.Sleep(24 * time.Hour) {
			if err := u.check(file); err != nil {
				log.Printf("Update: no answer about new versions: %v", err)
				continue
			}
			u.mu.Lock()
			version, page := u.version, u.page
			u.mu.Unlock()
			found(version, page, first)
			first = false
		}
	}()
	return u
}

func (u *updates) check(file string) error {
	client := http.Client{Timeout: 15 * time.Second}
	request, err := http.NewRequest("GET", file, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "fastvideo-update")
	request.Header.Set("Cache-Control", "no-cache")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New(response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	if err != nil {
		return err
	}
	return u.take(data)
}

func (u *updates) take(data []byte) error {
	var content struct {
		Programs map[string]map[string]struct{ Version, Notes string }
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(data), "\uFEFF")), &content); err != nil {
		return err
	}
	entry := content.Programs["omt-lanshare"]["macos"]
	if !newerVersion(entry.Version, version) || !strings.HasPrefix(entry.Notes, updatePages) {
		entry.Version, entry.Notes = "", ""
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if entry.Version != "" && entry.Version != u.version {
		log.Printf("Update: version %s is available", entry.Version)
	}
	u.version, u.page = entry.Version, entry.Notes
	return nil
}

// newerVersion compares numbers, not letters: 0.1.0.100 is newer than 0.1.0.99.
func newerVersion(a, b string) bool {
	if !versionForm.MatchString(a) || !versionForm.MatchString(b) {
		return false
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		n, _ := strconv.Atoi(x[i])
		m, _ := strconv.Atoi(y[i])
		if n != m {
			return n > m
		}
	}
	return false
}
