package tuitest

import (
	"fmt"
	"net"
)

func ClosedPortError() error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	_, err = net.Dial("tcp", addr)
	if err == nil {
		panic("dialled a closed port")
	}
	return fmt.Errorf("call the utena server: %w", err)
}
