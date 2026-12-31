package main

// The program's own name in the local network: <name>.local, announced by the Bonjour service of macOS,
// one address record per network connection.

/*
#include <dns_sd.h>
#include <stdlib.h>
extern void goNameAnswer(int error);
static void nameAnswer(DNSServiceRef service, DNSRecordRef record, DNSServiceFlags flags, DNSServiceErrorType error, void *context) {
	goNameAnswer(error);
}
static int nameAdd(DNSServiceRef service, uint32_t interface, const char *name, uint32_t address) {
	DNSRecordRef record;
	return DNSServiceRegisterRecord(service, &record, kDNSServiceFlagsUnique, interface, name,
		kDNSServiceType_A, kDNSServiceClass_IN, 4, &address, 120, nameAnswer, NULL);
}
*/
import "C"

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

type nameAddress struct {
	index   int
	address [4]byte
}

func nameAddresses() (list []nameAddress) {
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagMulticast == 0 {
			continue
		}
		addresses, _ := i.Addrs()
		for _, a := range addresses {
			if n, ok := a.(*net.IPNet); ok {
				if ip := n.IP.To4(); ip != nil && !ip.IsLinkLocalUnicast() {
					list = append(list, nameAddress{i.Index, [4]byte(ip)})
				}
			}
		}
	}
	return list
}

var nameTaken atomic.Bool

//export goNameAnswer
func goNameAnswer(result C.int) {
	if result == C.kDNSServiceErr_NameConflict {
		if !nameTaken.Swap(true) {
			log.Print("Another device in the network already has this name")
		}
	} else if result != 0 {
		log.Printf("Bonjour answered %d for the name", int(result))
	}
}

// nameProblem is shown on the setup page.
func nameProblem() string {
	if nameTaken.Load() {
		return "Another device in the network already uses this name. Choose another one in the settings."
	}
	return ""
}

type announcement struct {
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

func (a *announcement) Close() error {
	a.once.Do(func() { close(a.stop) })
	<-a.done
	return nil
}

func register(name string, addresses []nameAddress) (C.DNSServiceRef, error) {
	var service C.DNSServiceRef
	if e := C.DNSServiceCreateConnection(&service); e != 0 {
		return nil, fmt.Errorf("Bonjour error %d", int(e))
	}
	full := C.CString(name + ".local.")
	defer C.free(unsafe.Pointer(full))
	for _, a := range addresses {
		if e := C.nameAdd(service, C.uint32_t(a.index), full, C.uint32_t(binary.NativeEndian.Uint32(a.address[:]))); e != 0 {
			C.DNSServiceRefDeallocate(service)
			return nil, fmt.Errorf("Bonjour error %d", int(e))
		}
	}
	return service, nil
}

// advertise announces name.local until the result is closed, and again whenever the addresses of the Mac change.
func advertise(name string) (io.Closer, error) {
	nameTaken.Store(false)
	addresses := nameAddresses()
	service, err := register(name, addresses)
	if err != nil {
		return nil, err
	}
	a := &announcement{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(a.done)
		checked := time.Now()
		for {
			select {
			case <-a.stop:
				if service != nil {
					C.DNSServiceRefDeallocate(service)
				}
				return
			default:
			}
			if service == nil {
				time.Sleep(500 * time.Millisecond)
			} else {
				poll := []unix.PollFd{{Fd: int32(C.DNSServiceRefSockFD(service)), Events: unix.POLLIN}}
				if n, _ := unix.Poll(poll, 500); n > 0 && C.DNSServiceProcessResult(service) != 0 { // the service of macOS was restarted
					C.DNSServiceRefDeallocate(service)
					service, addresses = nil, nil
				}
			}
			if time.Since(checked) < 5*time.Second {
				continue
			}
			checked = time.Now()
			now := nameAddresses()
			if service != nil && fmt.Sprint(now) == fmt.Sprint(addresses) {
				continue
			}
			if service != nil {
				C.DNSServiceRefDeallocate(service)
			}
			nameTaken.Store(false)
			if service, err = register(name, now); err != nil {
				service = nil
			}
			addresses = now
		}
	}()
	return a, nil
}
