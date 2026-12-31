package main

import "sync/atomic"

// The computer's load for the footer of the program window; measured in system_windows.go and system_darwin.go.

// sentBytes counts what the viewers get: RTP payload plus about 50 bytes per packet
// (RTP 12, SRTP tag 10, UDP 8, IPv4 20).
var sentBytes atomic.Uint64

const packetOverhead = 50

type systemStats struct {
	CPUName  string  `json:"cpuName"`
	CPU      float64 `json:"cpu"`      // % of all cores
	CPUOwn   float64 `json:"cpuOwn"`   // LANshare, % of all cores
	RAMTotal uint64  `json:"ramTotal"` // bytes
	RAMUsed  uint64  `json:"ramUsed"`  // bytes
	RAMOwn   uint64  `json:"ramOwn"`   // working sets of LANshare's processes
	NetOut   float64 `json:"netOut"`   // Mbit/s, all hardware adapters
	NetIn    float64 `json:"netIn"`    // Mbit/s
	NetOwn   float64 `json:"netOwn"`   // Mbit/s to the viewers
	GPUName  string  `json:"gpuName"`  // empty without NVML
	GPU      int     `json:"gpu"`      // %, -1 unknown
	Encoder  int     `json:"encoder"`  // %, -1 unknown
	Valid    bool    `json:"valid"`    // false until two samples exist
}

func (s *systemSampler) stats() systemStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest
}

func clampPercent(v float64) float64 { return min(100, max(0, v)) }
