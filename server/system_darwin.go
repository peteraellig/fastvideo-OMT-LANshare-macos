package main

// CPU, memory and network of the Mac from Mach and sysctl, LANshare's share from its own processes, the load of the
// graphics processor from its driver. macOS does not tell the load of the video encoder.

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <IOKit/IOKitLib.h>
#include <libproc.h>
#include <mach/mach.h>
#include <mach/mach_time.h>
#include <net/if.h>
#include <net/if_dl.h>
#include <net/if_types.h>
#include <net/route.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/sysctl.h>
#include <unistd.h>

static int cpuTicks(uint64_t *busy, uint64_t *total) {
	host_cpu_load_info_data_t info;
	mach_msg_type_number_t n = HOST_CPU_LOAD_INFO_COUNT;
	if (host_statistics(mach_host_self(), HOST_CPU_LOAD_INFO, (host_info_t)&info, &n) != KERN_SUCCESS) return 0;
	*busy = (uint64_t)info.cpu_ticks[CPU_STATE_USER] + info.cpu_ticks[CPU_STATE_SYSTEM] + info.cpu_ticks[CPU_STATE_NICE];
	*total = *busy + info.cpu_ticks[CPU_STATE_IDLE];
	return 1;
}

// Memory in use as Activity Monitor counts it (programs, wired, compressed).
static uint64_t memoryUsed(void) {
	vm_statistics64_data_t vm;
	mach_msg_type_number_t n = HOST_VM_INFO64_COUNT;
	vm_size_t page = 0;
	if (host_statistics64(mach_host_self(), HOST_VM_INFO64, (host_info64_t)&vm, &n) != KERN_SUCCESS) return 0;
	host_page_size(mach_host_self(), &page);
	uint64_t app = vm.internal_page_count > vm.purgeable_count ? vm.internal_page_count - vm.purgeable_count : 0;
	return (app + vm.wire_count + vm.compressor_page_count) * (uint64_t)page;
}

static uint64_t memoryTotal(void) {
	uint64_t size = 0;
	size_t length = sizeof size;
	return sysctlbyname("hw.memsize", &size, &length, NULL, 0) == 0 ? size : 0;
}

// This program and the media processes: CPU time in ns (ended ones included) and memory.
static void ownUse(uint64_t *cpu, uint64_t *memory) {
	struct mach_timebase_info base;
	mach_timebase_info(&base);
	struct rusage ended;
	*cpu = *memory = 0;
	if (getrusage(RUSAGE_CHILDREN, &ended) == 0)
		*cpu = (uint64_t)(ended.ru_utime.tv_sec + ended.ru_stime.tv_sec) * 1000000000ull + (uint64_t)(ended.ru_utime.tv_usec + ended.ru_stime.tv_usec) * 1000ull;
	pid_t pids[128];
	int n = proc_listchildpids(getpid(), pids, sizeof(pids) - sizeof(pid_t));
	if (n < 0) n = 0;
	if (n > 127) n = 127;
	pids[n++] = getpid();
	for (int i = 0; i < n; i++) {
		struct rusage_info_v2 use;
		if (proc_pid_rusage(pids[i], RUSAGE_INFO_V2, (rusage_info_t *)&use) != 0) continue;
		*cpu += (use.ri_user_time + use.ri_system_time) * base.numer / base.denom;
		*memory += use.ri_phys_footprint;
	}
}

// Bytes of the network connections of the Mac (en0, en1, ...); bridges and tunnels would count twice.
static void networkBytes(uint64_t *in, uint64_t *out) {
	int query[] = {CTL_NET, PF_ROUTE, 0, 0, NET_RT_IFLIST2, 0};
	size_t size = 0;
	*in = *out = 0;
	if (sysctl(query, 6, NULL, &size, NULL, 0) != 0) return;
	size += 4096;
	char *data = malloc(size);
	if (data && sysctl(query, 6, data, &size, NULL, 0) == 0) {
		for (char *at = data; at + sizeof(struct if_msghdr) <= data + size;) {
			struct if_msghdr *head = (struct if_msghdr *)at;
			if (head->ifm_msglen == 0) break;
			if (head->ifm_type == RTM_IFINFO2) {
				struct if_msghdr2 *info = (struct if_msghdr2 *)at;
				struct sockaddr_dl *link = (struct sockaddr_dl *)(info + 1);
				if ((info->ifm_flags & IFF_UP) && link->sdl_nlen > 2 && strncmp(link->sdl_data, "en", 2) == 0) {
					*in += info->ifm_data.ifi_ibytes;
					*out += info->ifm_data.ifi_obytes;
				}
			}
			at += head->ifm_msglen;
		}
	}
	free(data);
}

static int gpuLoad(void) {
	io_iterator_t list;
	int load = -1;
	if (IOServiceGetMatchingServices(kIOMainPortDefault, IOServiceMatching("IOAccelerator"), &list) != KERN_SUCCESS) return -1;
	for (io_object_t one; (one = IOIteratorNext(list)); IOObjectRelease(one)) {
		CFDictionaryRef all = IORegistryEntryCreateCFProperty(one, CFSTR("PerformanceStatistics"), kCFAllocatorDefault, 0);
		if (!all) continue;
		CFNumberRef number = CFGetTypeID(all) == CFDictionaryGetTypeID() ? CFDictionaryGetValue(all, CFSTR("Device Utilization %")) : NULL;
		int value;
		if (number && CFGetTypeID(number) == CFNumberGetTypeID() && CFNumberGetValue(number, kCFNumberIntType, &value) && value > load) load = value;
		CFRelease(all);
	}
	IOObjectRelease(list);
	return load > 100 ? 100 : load;
}
*/
import "C"

import (
	"runtime"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type systemSampler struct {
	mu      sync.Mutex
	latest  systemStats
	cpuName string
	// previous sample
	at                                time.Time
	busy, total, ownCPU, in, out, own uint64
}

func startSystemSampler() *systemSampler {
	s := &systemSampler{}
	s.cpuName, _ = unix.Sysctl("machdep.cpu.brand_string")
	s.sample()
	go func() {
		for range time.Tick(2 * time.Second) {
			s.sample()
		}
	}()
	return s
}

func (s *systemSampler) sample() {
	now := time.Now()
	st := systemStats{CPUName: s.cpuName, GPUName: "graphics", GPU: int(C.gpuLoad()), Encoder: -1}
	var busyC, totalC, ownC, memoryC, inC, outC C.uint64_t
	ok := C.cpuTicks(&busyC, &totalC) != 0
	C.ownUse(&ownC, &memoryC)
	C.networkBytes(&inC, &outC)
	busy, total, ownCPU, in, out, own := uint64(busyC), uint64(totalC), uint64(ownC), uint64(inC), uint64(outC), sentBytes.Load()
	since := func(now, before uint64) float64 {
		if now < before { // a connection or a process is gone
			return 0
		}
		return float64(now - before)
	}
	if seconds := now.Sub(s.at).Seconds(); ok && !s.at.IsZero() && total > s.total && seconds > 0 {
		st.CPU = clampPercent(100 * since(busy, s.busy) / float64(total-s.total))
		st.CPUOwn = clampPercent(100 * since(ownCPU, s.ownCPU) / 1e9 / seconds / float64(runtime.NumCPU()))
		mbit := func(now, before uint64) float64 { return since(now, before) * 8 / seconds / 1e6 }
		st.NetIn, st.NetOut, st.NetOwn = mbit(in, s.in), mbit(out, s.out), mbit(own, s.own)
		st.Valid = true
	}
	s.at, s.busy, s.total, s.ownCPU, s.in, s.out, s.own = now, busy, total, ownCPU, in, out, own
	st.RAMTotal, st.RAMUsed, st.RAMOwn = uint64(C.memoryTotal()), uint64(C.memoryUsed()), uint64(memoryC)
	s.mu.Lock()
	s.latest = st
	s.mu.Unlock()
}
