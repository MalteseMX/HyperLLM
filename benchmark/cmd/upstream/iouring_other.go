//go:build !linux

package main

import "errors"

type ioUringSender struct{}

func newIOUringSender(uint32) (*ioUringSender, error) {
	return nil, errors.New("io_uring is only supported on linux")
}

func (*ioUringSender) close()                               {}
func (*ioUringSender) enqueueSend(int, []byte, uint64) bool { return false }
func (*ioUringSender) submit(uint32) error                  { return nil }
func (*ioUringSender) flushCompletions()                    {}
func (*ioUringSender) reap(func(uint64, int32)) int         { return 0 }
