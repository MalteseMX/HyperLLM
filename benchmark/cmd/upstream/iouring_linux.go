//go:build linux

package main

import (
	"errors"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	sysIOUringSetup = 425
	sysIOUringEnter = 426

	ioUringOffSQRing = 0
	ioUringOffCQRing = 0x8000000
	ioUringOffSQEs   = 0x10000000

	ioUringSetupCQSize       = 1 << 3
	ioUringSetupCoopTaskrun  = 1 << 8
	ioUringSetupSingleIssuer = 1 << 12
	ioUringSetupDeferTaskrun = 1 << 13

	ioUringFeatSingleMmap = 1 << 0

	ioUringEnterGetEvents = 1 << 0

	ioUringOpSend = 26

	msgDontWait = 0x40
	msgNoSignal = 0x4000
)

type ioSqringOffsets struct {
	head        uint32
	tail        uint32
	ringMask    uint32
	ringEntries uint32
	flags       uint32
	dropped     uint32
	array       uint32
	resv1       uint32
	userAddr    uint64
}

type ioCqringOffsets struct {
	head        uint32
	tail        uint32
	ringMask    uint32
	ringEntries uint32
	overflow    uint32
	cqes        uint32
	flags       uint32
	resv1       uint32
	userAddr    uint64
}

type ioUringParams struct {
	sqEntries    uint32
	cqEntries    uint32
	flags        uint32
	sqThreadCPU  uint32
	sqThreadIdle uint32
	features     uint32
	wqFD         uint32
	resv         [3]uint32
	sqOff        ioSqringOffsets
	cqOff        ioCqringOffsets
}

type ioUringSQE struct {
	opcode      uint8
	flags       uint8
	ioprio      uint16
	fd          int32
	off         uint64
	addr        uint64
	len         uint32
	opFlags     uint32
	userData    uint64
	bufIndex    uint16
	personality uint16
	spliceFDIn  int32
	addr3       uint64
	pad         uint64
}

type ioUringCQE struct {
	userData uint64
	res      int32
	flags    uint32
}

func init() {
	if unsafe.Sizeof(ioUringParams{}) != 120 || unsafe.Sizeof(ioUringSQE{}) != 64 || unsafe.Sizeof(ioUringCQE{}) != 16 {
		panic("unexpected io_uring struct layout")
	}
}

// ioUringSender batches independent single-frame IORING_OP_SEND operations across multiple
// connections into a single io_uring_enter syscall. Owned strictly by one shard OS thread.
type ioUringSender struct {
	fd int

	sqRingMem []byte
	cqRingMem []byte
	sqesMem   []byte
	singleMap bool

	sqHead    *uint32
	sqTail    *uint32
	sqMask    uint32
	sqEntries uint32
	sqes      []ioUringSQE

	cqHead    *uint32
	cqTail    *uint32
	cqMask    uint32
	cqEntries uint32
	cqes      []ioUringCQE

	localSQTail uint32
	pending     uint32
}

func newIOUringSender(sqEntries uint32) (*ioUringSender, error) {
	if sqEntries == 0 || (sqEntries&(sqEntries-1)) != 0 {
		return nil, errors.New("sqEntries must be power of two")
	}

	// Prefer single-issuer + defer/coop taskrun flags on modern kernels, falling back gracefully.
	flagCandidates := []uint32{
		ioUringSetupCQSize | ioUringSetupSingleIssuer | ioUringSetupDeferTaskrun,
		ioUringSetupCQSize | ioUringSetupSingleIssuer | ioUringSetupCoopTaskrun,
		ioUringSetupCQSize,
		0,
	}

	var (
		params ioUringParams
		ringFD int
		lastEr error
	)
	for _, flags := range flagCandidates {
		params = ioUringParams{flags: flags}
		if flags&ioUringSetupCQSize != 0 {
			params.cqEntries = sqEntries * 4
		}
		r1, _, errno := syscall.Syscall(
			sysIOUringSetup,
			uintptr(sqEntries),
			uintptr(unsafe.Pointer(&params)),
			0,
		)
		if errno == 0 {
			ringFD = int(r1)
			lastEr = nil
			break
		}
		lastEr = errno
	}
	if lastEr != nil {
		return nil, lastEr
	}

	s := &ioUringSender{fd: ringFD}
	sqRingSize := int(params.sqOff.array) + int(params.sqEntries)*4
	cqRingSize := int(params.cqOff.cqes) + int(params.cqEntries)*int(unsafe.Sizeof(ioUringCQE{}))

	if params.features&ioUringFeatSingleMmap != 0 {
		if cqRingSize > sqRingSize {
			sqRingSize = cqRingSize
		}
		cqRingSize = sqRingSize
		s.singleMap = true
	}

	var err error
	s.sqRingMem, err = syscall.Mmap(ringFD, ioUringOffSQRing, sqRingSize, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED|syscall.MAP_POPULATE)
	if err != nil {
		_ = syscall.Close(ringFD)
		return nil, err
	}

	if s.singleMap {
		s.cqRingMem = s.sqRingMem
	} else {
		s.cqRingMem, err = syscall.Mmap(ringFD, ioUringOffCQRing, cqRingSize, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED|syscall.MAP_POPULATE)
		if err != nil {
			_ = syscall.Munmap(s.sqRingMem)
			_ = syscall.Close(ringFD)
			return nil, err
		}
	}

	sqesSize := int(params.sqEntries) * int(unsafe.Sizeof(ioUringSQE{}))
	s.sqesMem, err = syscall.Mmap(ringFD, ioUringOffSQEs, sqesSize, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED|syscall.MAP_POPULATE)
	if err != nil {
		if !s.singleMap {
			_ = syscall.Munmap(s.cqRingMem)
		}
		_ = syscall.Munmap(s.sqRingMem)
		_ = syscall.Close(ringFD)
		return nil, err
	}

	sqBase := unsafe.Pointer(&s.sqRingMem[0])
	cqBase := unsafe.Pointer(&s.cqRingMem[0])

	s.sqHead = (*uint32)(unsafe.Add(sqBase, params.sqOff.head))
	s.sqTail = (*uint32)(unsafe.Add(sqBase, params.sqOff.tail))
	s.sqMask = *(*uint32)(unsafe.Add(sqBase, params.sqOff.ringMask))
	s.sqEntries = *(*uint32)(unsafe.Add(sqBase, params.sqOff.ringEntries))
	sqArray := unsafe.Slice((*uint32)(unsafe.Add(sqBase, params.sqOff.array)), s.sqEntries)
	for i := uint32(0); i < s.sqEntries; i++ {
		sqArray[i] = i
	}
	s.sqes = unsafe.Slice((*ioUringSQE)(unsafe.Pointer(&s.sqesMem[0])), s.sqEntries)
	s.localSQTail = atomic.LoadUint32(s.sqTail)

	s.cqHead = (*uint32)(unsafe.Add(cqBase, params.cqOff.head))
	s.cqTail = (*uint32)(unsafe.Add(cqBase, params.cqOff.tail))
	s.cqMask = *(*uint32)(unsafe.Add(cqBase, params.cqOff.ringMask))
	s.cqEntries = *(*uint32)(unsafe.Add(cqBase, params.cqOff.ringEntries))
	s.cqes = unsafe.Slice((*ioUringCQE)(unsafe.Add(cqBase, params.cqOff.cqes)), s.cqEntries)

	return s, nil
}

func (r *ioUringSender) close() {
	if r == nil {
		return
	}
	if len(r.sqesMem) > 0 {
		_ = syscall.Munmap(r.sqesMem)
		r.sqesMem = nil
	}
	if !r.singleMap && len(r.cqRingMem) > 0 {
		_ = syscall.Munmap(r.cqRingMem)
		r.cqRingMem = nil
	}
	if len(r.sqRingMem) > 0 {
		_ = syscall.Munmap(r.sqRingMem)
		r.sqRingMem = nil
	}
	if r.fd > 0 {
		_ = syscall.Close(r.fd)
		r.fd = -1
	}
}

// enqueueSend stages a single non-blocking IORING_OP_SEND for one frame on one socket.
// Returns false if the SQ ring is currently full and must be flushed first.
func (r *ioUringSender) enqueueSend(fd int, buf []byte, userData uint64) bool {
	if len(buf) == 0 {
		return true
	}
	head := atomic.LoadUint32(r.sqHead)
	if r.localSQTail-head >= r.sqEntries {
		return false
	}
	sqe := &r.sqes[r.localSQTail&r.sqMask]
	*sqe = ioUringSQE{
		opcode:   ioUringOpSend,
		fd:       int32(fd),
		addr:     uint64(uintptr(unsafe.Pointer(&buf[0]))),
		len:      uint32(len(buf)),
		opFlags:  msgDontWait | msgNoSignal,
		userData: userData,
	}
	r.localSQTail++
	r.pending++
	return true
}

// submit pushes all staged SQEs to the kernel in a single io_uring_enter syscall
// and processes ready completions (including DEFER_TASKRUN work).
func (r *ioUringSender) submit(minComplete uint32) error {
	toSubmit := r.pending
	if toSubmit > 0 {
		atomic.StoreUint32(r.sqTail, r.localSQTail)
		r.pending = 0
	}
	if toSubmit == 0 && minComplete == 0 {
		return nil
	}
	for {
		r1, _, errno := syscall.Syscall6(
			sysIOUringEnter,
			uintptr(r.fd),
			uintptr(toSubmit),
			uintptr(minComplete),
			uintptr(ioUringEnterGetEvents),
			0,
			0,
		)
		if errno == 0 {
			submitted := uint32(r1)
			if submitted < toSubmit {
				toSubmit -= submitted
				continue
			}
			return nil
		}
		if errno == syscall.EINTR {
			continue
		}
		return errno
	}
}

// flushCompletions invokes io_uring_enter with GETEVENTS (0 submissions) when needed to drain
// deferred task_work completions.
func (r *ioUringSender) flushCompletions() {
	_, _, _ = syscall.Syscall6(
		sysIOUringEnter,
		uintptr(r.fd),
		0,
		0,
		uintptr(ioUringEnterGetEvents),
		0,
		0,
	)
}

// reap iterates over all currently available CQEs without making a syscall.
func (r *ioUringSender) reap(fn func(userData uint64, res int32)) int {
	head := *r.cqHead
	tail := atomic.LoadUint32(r.cqTail)
	count := 0
	for head != tail {
		cqe := r.cqes[head&r.cqMask]
		fn(cqe.userData, cqe.res)
		head++
		count++
	}
	if count > 0 {
		atomic.StoreUint32(r.cqHead, head)
	}
	return count
}
