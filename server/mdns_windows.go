package main

// The program's own name in the local network (mDNS / Bonjour, as printers do): <name>.local

import (
	"io"
	"net"

	"github.com/pion/mdns/v2"
	"golang.org/x/net/ipv4"
)

// advertise answers questions for name.local until the result is closed.
func advertise(name string) (io.Closer, error) {
	address, err := net.ResolveUDPAddr("udp4", mdns.DefaultAddressIPv4)
	if err != nil {
		return nil, err
	}
	socket, err := net.ListenUDP("udp4", address)
	if err != nil {
		return nil, err
	}
	conn, err := mdns.Server(ipv4.NewPacketConn(socket), nil, &mdns.Config{LocalNames: []string{name + ".local"}})
	if err != nil {
		socket.Close()
		return nil, err
	}
	return conn, nil
}

// nameProblem: only the Mac notices when another device has the name.
func nameProblem() string { return "" }
