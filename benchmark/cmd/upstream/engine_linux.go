//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	soReusePort    = 15
	sysEventFD2    = 290
	sysEpollPwait2 = 441
	efdNonblock    = 0x800
	efdCloexec     = 0x80000
	epollRDHUP     = 0x2000

	ioUringSQSize = 1024
	maxBatchSQEs  = 512

	readHeaderTimeout = 10 * time.Second
	idleKeepAlive     = 90 * time.Second

	http400Close = "HTTP/1.1 400 Bad Request\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: 26\r\nConnection: close\r\n\r\ninvalid streaming request\n"
	http404Close = "HTTP/1.1 404 Not Found\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: 19\r\nConnection: close\r\n\r\n404 page not found\n"
	http405Close = "HTTP/1.1 405 Method Not Allowed\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: 14\r\nConnection: close\r\n\r\nPOST required\n"
	http100Cont  = "HTTP/1.1 100 Continue\r\n\r\n"
)

type connMode uint8

const (
	modeRead connMode = iota
	modeStream
	modeErrorResp
	modeDrainClose
)

type streamStage uint8

const (
	stageRole streamStage = iota
	stageContent
	stageEnd
	stageUsage
	stageDone
)

type shardConn struct {
	fd       int
	gen      uint32
	mode     connMode
	stage    streamStage
	inFlight bool
	closing  bool
	waitOut  bool
	inReady  bool

	// HTTP/1.1 request reading state
	keepAlive      bool
	headerDone     bool
	reqChunked     bool
	contentLength  int64
	bodyRead       int64
	headerStartNs  int64
	lastActiveNs   int64
	hdrBuf         []byte
	bodyBuf        []byte
	chunkRem       int64 // remaining bytes in current chunked-encoding chunk (-1 = need size line, -2 = need trailing CRLF after chunk)
	chunkLineStart int
	leftover       []byte

	// Active stream state
	frames     *streamFrames
	startNs    int64
	dueNs      int64
	sent       int
	curCount   int
	pending    []byte
	heapIdx    int
	streamOpen bool // true while counted in shard.active
}

type dueHeap []*shardConn

func (h *dueHeap) push(c *shardConn) {
	c.heapIdx = len(*h)
	*h = append(*h, c)
	h.siftUp(c.heapIdx)
}

func (h *dueHeap) pop() *shardConn {
	old := *h
	n := len(old)
	c := old[0]
	old[0] = old[n-1]
	old[0].heapIdx = 0
	old[n-1] = nil
	*h = old[:n-1]
	c.heapIdx = -1
	if len(*h) > 0 {
		h.siftDown(0)
	}
	return c
}

func (h *dueHeap) remove(c *shardConn) {
	idx := c.heapIdx
	if idx < 0 || idx >= len(*h) {
		return
	}
	old := *h
	last := len(old) - 1
	c.heapIdx = -1
	if idx == last {
		old[last] = nil
		*h = old[:last]
		return
	}
	moved := old[last]
	old[idx] = moved
	moved.heapIdx = idx
	old[last] = nil
	*h = old[:last]
	if idx > 0 && (*h)[idx].dueNs < (*h)[(idx-1)/2].dueNs {
		h.siftUp(idx)
	} else {
		h.siftDown(idx)
	}
}

func (h dueHeap) siftUp(i int) {
	for i > 0 {
		p := (i - 1) / 2
		if h[i].dueNs >= h[p].dueNs {
			break
		}
		h[i], h[p] = h[p], h[i]
		h[i].heapIdx = i
		h[p].heapIdx = p
		i = p
	}
}

func (h dueHeap) siftDown(i int) {
	n := len(h)
	for {
		l := 2*i + 1
		if l >= n {
			break
		}
		smallest := l
		if r := l + 1; r < n && h[r].dueNs < h[l].dueNs {
			smallest = r
		}
		if h[i].dueNs <= h[smallest].dueNs {
			break
		}
		h[i], h[smallest] = h[smallest], h[i]
		h[i].heapIdx = i
		h[smallest].heapIdx = smallest
		i = smallest
	}
}

type engineShard struct {
	id       int
	srv      *server
	listenFD int
	epFD     int
	wakeFD   int
	ring     *ioUringSender

	connsByFD []*shardConn
	connList  []*shardConn // dense list for timeout sweeps
	nextGen   uint32
	heap      dueHeap
	prioReady []*shardConn // high-priority sends (roleFrame / error responses) to keep TTFT minimal
	prioHead  int
	ready     []*shardConn
	readyHead int

	// Local zero-lock pools (owned strictly by this shard OS thread)
	framePool []*streamFrames
	hdrPool   [][]byte
	bodyPool  [][]byte
	scratchRd []byte

	// Local ID allocator batch (avoids atomic op per request)
	idCur int64
	idEnd int64

	// Local stats counters flushed periodically to server (zero false sharing)
	activeDelta    int64
	startedDelta   int64
	completedDelta int64
	failedDelta    int64
	framesDelta    int64
	tokensDelta    int64
	lateNanosDelta int64
	lastFlushNs    int64
	lastSweepNs    int64

	// Monotonic clock origin
	monoOrigin time.Time
	wallOrigin int64

	stopping       atomic.Bool
	forceClose     atomic.Bool
	acceptClosed   bool
	noEpollPwait2  bool
	inFlightCount  int
	activeStreams  int
	epollEventsBuf [256]syscall.EpollEvent
}

type nativeEngine struct {
	srv    *server
	addr   string
	shards []*engineShard
	wg     sync.WaitGroup
}

func (s *server) serve(ctx context.Context) error {
	eng, err := startNativeEngine(ctx, s)
	if err != nil {
		return err
	}
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	eng.shutdown(shutdownCtx)
	return nil
}

func startNativeEngine(ctx context.Context, s *server) (*nativeEngine, error) {
	numShards := s.config.shards
	if numShards <= 0 {
		numShards = runtime.GOMAXPROCS(0)
	}
	if numShards < 1 {
		numShards = 1
	}

	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
				if err := syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReusePort, 1); err != nil {
					sockErr = err
				}
			}); err != nil {
				return err
			}
			return sockErr
		},
	}

	listeners := make([]*net.TCPListener, 0, numShards)
	closeListeners := func() {
		for _, ln := range listeners {
			_ = ln.Close()
		}
	}

	listenAddr := s.config.listen
	var actualAddr string
	for i := 0; i < numShards; i++ {
		target := listenAddr
		if i > 0 {
			target = actualAddr
		}
		ln, err := lc.Listen(ctx, "tcp", target)
		if err != nil {
			closeListeners()
			return nil, err
		}
		tcpLn, ok := ln.(*net.TCPListener)
		if !ok {
			_ = ln.Close()
			closeListeners()
			return nil, errors.New("expected TCP listener")
		}
		if i == 0 {
			actualAddr = tcpLn.Addr().String()
		}
		listeners = append(listeners, tcpLn)
	}

	eng := &nativeEngine{
		srv:    s,
		addr:   actualAddr,
		shards: make([]*engineShard, 0, numShards),
	}

	useIOUring := s.config.ioUring
	var ringFallbackOnce sync.Once
	readyCh := make(chan error, numShards)

	for i := 0; i < numShards; i++ {
		f, err := listeners[i].File()
		_ = listeners[i].Close()
		if err != nil {
			for j := i + 1; j < numShards; j++ {
				_ = listeners[j].Close()
			}
			eng.closeCreatedShards()
			return nil, err
		}
		lfd := int(f.Fd())
		// Duplicate FD so closing *os.File doesn't close our listen FD, and keep it detached from Go netpoller.
		dupFD, err := syscall.Dup(lfd)
		_ = f.Close()
		if err != nil {
			for j := i + 1; j < numShards; j++ {
				_ = listeners[j].Close()
			}
			eng.closeCreatedShards()
			return nil, err
		}
		syscall.CloseOnExec(dupFD)
		if err := syscall.SetNonblock(dupFD, true); err != nil {
			_ = syscall.Close(dupFD)
			for j := i + 1; j < numShards; j++ {
				_ = listeners[j].Close()
			}
			eng.closeCreatedShards()
			return nil, err
		}

		epFD, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
		if err != nil {
			_ = syscall.Close(dupFD)
			for j := i + 1; j < numShards; j++ {
				_ = listeners[j].Close()
			}
			eng.closeCreatedShards()
			return nil, err
		}

		wakeFD, err := createEventFD()
		if err != nil {
			_ = syscall.Close(epFD)
			_ = syscall.Close(dupFD)
			for j := i + 1; j < numShards; j++ {
				_ = listeners[j].Close()
			}
			eng.closeCreatedShards()
			return nil, err
		}

		if err := epollAdd(epFD, dupFD, syscall.EPOLLIN); err != nil {
			_ = syscall.Close(wakeFD)
			_ = syscall.Close(epFD)
			_ = syscall.Close(dupFD)
			for j := i + 1; j < numShards; j++ {
				_ = listeners[j].Close()
			}
			eng.closeCreatedShards()
			return nil, err
		}
		if err := epollAdd(epFD, wakeFD, syscall.EPOLLIN); err != nil {
			_ = syscall.Close(wakeFD)
			_ = syscall.Close(epFD)
			_ = syscall.Close(dupFD)
			for j := i + 1; j < numShards; j++ {
				_ = listeners[j].Close()
			}
			eng.closeCreatedShards()
			return nil, err
		}

		now := time.Now()
		sh := &engineShard{
			id:         i,
			srv:        s,
			listenFD:   dupFD,
			epFD:       epFD,
			wakeFD:     wakeFD,
			connsByFD:  make([]*shardConn, 1024),
			scratchRd:  make([]byte, 64*1024),
			monoOrigin: now,
			wallOrigin: now.Unix(),
		}
		eng.shards = append(eng.shards, sh)
	}

	var activeRings atomic.Int32
	for _, sh := range eng.shards {
		eng.wg.Add(1)
		go func(sh *engineShard) {
			defer eng.wg.Done()
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			if useIOUring {
				ring, err := newIOUringSender(ioUringSQSize)
				if err != nil {
					ringFallbackOnce.Do(func() {
						log.Printf("io_uring unavailable (%v); falling back to non-blocking write", err)
					})
				} else {
					sh.ring = ring
					activeRings.Add(1)
				}
			}
			readyCh <- nil
			sh.run()
		}(sh)
	}

	for i := 0; i < numShards; i++ {
		if err := <-readyCh; err != nil {
			eng.shutdown(context.Background())
			return nil, err
		}
	}

	mode := "write"
	if activeRings.Load() == int32(numShards) {
		mode = "io_uring"
	} else if activeRings.Load() > 0 {
		mode = fmt.Sprintf("hybrid(%d/%d io_uring)", activeRings.Load(), numShards)
	}
	log.Printf("simulated upstream listening on %s (shards=%d sender=%s)", eng.addr, numShards, mode)
	return eng, nil
}

func (e *nativeEngine) closeCreatedShards() {
	for _, sh := range e.shards {
		_ = syscall.Close(sh.wakeFD)
		_ = syscall.Close(sh.epFD)
		_ = syscall.Close(sh.listenFD)
	}
}

func (e *nativeEngine) shutdown(ctx context.Context) {
	for _, sh := range e.shards {
		sh.stopping.Store(true)
		sh.wake()
	}
	done := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		for _, sh := range e.shards {
			sh.forceClose.Store(true)
			sh.wake()
		}
		<-done
	}
}

func createEventFD() (int, error) {
	r1, _, errno := syscall.Syscall(sysEventFD2, 0, efdNonblock|efdCloexec, 0)
	if errno != 0 {
		return -1, errno
	}
	return int(r1), nil
}

func (sh *engineShard) wake() {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], 1)
	_, _ = syscall.Write(sh.wakeFD, buf[:])
}

func (sh *engineShard) drainWake() {
	var buf [8]byte
	_, _ = syscall.Read(sh.wakeFD, buf[:])
}

func epollAdd(epFD, fd int, events uint32) error {
	ev := syscall.EpollEvent{Events: events, Fd: int32(fd)}
	return syscall.EpollCtl(epFD, syscall.EPOLL_CTL_ADD, fd, &ev)
}

func epollMod(epFD, fd int, events uint32) error {
	ev := syscall.EpollEvent{Events: events, Fd: int32(fd)}
	return syscall.EpollCtl(epFD, syscall.EPOLL_CTL_MOD, fd, &ev)
}

func epollDel(epFD, fd int) {
	_ = syscall.EpollCtl(epFD, syscall.EPOLL_CTL_DEL, fd, nil)
}

func (sh *engineShard) nowNs() int64 {
	return time.Since(sh.monoOrigin).Nanoseconds()
}

func (sh *engineShard) nowUnix(nowNs int64) int64 {
	return sh.wallOrigin + nowNs/int64(time.Second)
}

func (sh *engineShard) nextStreamID() int64 {
	if sh.idCur >= sh.idEnd {
		const batch = 256
		end := sh.srv.idAlloc.Add(batch)
		sh.idCur = end - batch
		sh.idEnd = end
	}
	sh.idCur++
	return sh.idCur
}

func (sh *engineShard) run() {
	defer sh.cleanupAll()

	for {
		if sh.forceClose.Load() {
			return
		}
		if sh.stopping.Load() {
			if !sh.acceptClosed {
				epollDel(sh.epFD, sh.listenFD)
				_ = syscall.Close(sh.listenFD)
				sh.listenFD = -1
				sh.acceptClosed = true
				// Close idle Keep-Alive connections right away; let active streams finish.
				for i := len(sh.connList) - 1; i >= 0; i-- {
					c := sh.connList[i]
					if c.mode == modeRead && !c.headerDone && len(c.hdrBuf) == 0 && !c.inFlight {
						sh.destroyConn(c, false)
					}
				}
			}
			if sh.activeStreams == 0 && sh.inFlightCount == 0 && len(sh.connList) == 0 {
				return
			}
		}

		now := sh.nowNs()

		// 1. Compute precise wait duration for epoll_pwait2.
		var waitNs int64 = int64(100 * time.Millisecond)
		if sh.hasReady() {
			waitNs = 0
		} else if len(sh.heap) > 0 {
			diff := sh.heap[0].dueNs - now
			if diff <= 0 {
				waitNs = 0
			} else if diff < waitNs {
				waitNs = diff
			}
		}
		if sh.inFlightCount > 0 && waitNs > int64(500*time.Microsecond) {
			waitNs = int64(500 * time.Microsecond)
		}

		// 2. Always poll epoll before sending so new accepts, reads, and EPOLLOUT are never starved.
		n, err := sh.epollWait(waitNs)
		if err != nil && err != syscall.EINTR {
			log.Printf("shard %d epoll wait error: %v", sh.id, err)
			return
		}

		now = sh.nowNs()

		// 3. Reap any completions ready before dispatching new sends.
		if sh.ring != nil {
			sh.reapRing(true)
		}

		// 4. Process epoll events (new connections and requests enqueue into prioReady for minimal TTFT).
		for i := 0; i < n; i++ {
			ev := sh.epollEventsBuf[i]
			fd := int(ev.Fd)
			if fd == sh.wakeFD {
				sh.drainWake()
				continue
			}
			if fd == sh.listenFD {
				sh.acceptAll(now)
				continue
			}
			if fd < 0 || fd >= len(sh.connsByFD) {
				continue
			}
			c := sh.connsByFD[fd]
			if c == nil {
				continue
			}
			sh.handleConnEvent(c, ev.Events, now)
		}

		// 5. Pop all due content frames into normal ready queue, then flush one bounded batch
		// (prioReady first, then currently queued ready items; newly chained frames wait for next loop
		// iteration so epoll/accept/readHTTP can never be starved).
		sh.popDueStreams(now)
		sh.flushReadySends(now)

		// 6. Periodically flush local stats to global counters & sweep timeouts.
		if now-sh.lastFlushNs >= int64(10*time.Millisecond) {
			sh.flushStats()
			sh.lastFlushNs = now
		}
		if now-sh.lastSweepNs >= int64(time.Second) {
			sh.sweepTimeouts(now)
			sh.lastSweepNs = now
		}
	}
}

func (sh *engineShard) epollWait(waitNs int64) (int, error) {
	if !sh.noEpollPwait2 {
		var ts syscall.Timespec
		if waitNs > 0 {
			ts.Sec = waitNs / int64(time.Second)
			ts.Nsec = waitNs % int64(time.Second)
		}
		r1, _, errno := syscall.Syscall6(
			sysEpollPwait2,
			uintptr(sh.epFD),
			uintptr(unsafe.Pointer(&sh.epollEventsBuf[0])),
			uintptr(len(sh.epollEventsBuf)),
			uintptr(unsafe.Pointer(&ts)),
			0,
			0,
		)
		if errno == 0 {
			return int(r1), nil
		}
		if errno != syscall.ENOSYS {
			return 0, errno
		}
		sh.noEpollPwait2 = true
	}
	msec := int(waitNs / int64(time.Millisecond))
	if waitNs > 0 && msec == 0 {
		msec = 1
	}
	return syscall.EpollWait(sh.epFD, sh.epollEventsBuf[:], msec)
}

func (sh *engineShard) acceptAll(now int64) {
	for {
		nfd, _, err := syscall.Accept4(sh.listenFD, syscall.SOCK_NONBLOCK|syscall.SOCK_CLOEXEC)
		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				return
			}
			if err == syscall.EINTR {
				continue
			}
			return
		}
		_ = syscall.SetsockoptInt(nfd, syscall.IPPROTO_TCP, syscall.TCP_NODELAY, 1)
		if err := epollAdd(sh.epFD, nfd, syscall.EPOLLIN|epollRDHUP); err != nil {
			_ = syscall.Close(nfd)
			continue
		}
		sh.nextGen++
		c := &shardConn{
			fd:           nfd,
			gen:          sh.nextGen,
			mode:         modeRead,
			keepAlive:    true,
			lastActiveNs: now,
			heapIdx:      -1,
			chunkRem:     -1,
		}
		sh.registerConn(c)
	}
}

func (sh *engineShard) registerConn(c *shardConn) {
	if c.fd >= len(sh.connsByFD) {
		newCap := len(sh.connsByFD) * 2
		for newCap <= c.fd {
			newCap *= 2
		}
		grown := make([]*shardConn, newCap)
		copy(grown, sh.connsByFD)
		sh.connsByFD = grown
	}
	sh.connsByFD[c.fd] = c
	sh.connList = append(sh.connList, c)
}

func (sh *engineShard) handleConnEvent(c *shardConn, events uint32, now int64) {
	if events&(syscall.EPOLLERR|syscall.EPOLLHUP|epollRDHUP) != 0 {
		if c.mode == modeStream {
			sh.markStreamFailed(c)
			return
		}
		if c.mode == modeErrorResp || c.mode == modeDrainClose {
			sh.markClose(c)
			return
		}
		// In modeRead, drain any final buffered bytes on EPOLLIN before closing if present,
		// unless pure hangup with no readable data.
		if events&syscall.EPOLLIN == 0 {
			sh.markClose(c)
			return
		}
	}

	if events&syscall.EPOLLOUT != 0 && c.waitOut {
		c.waitOut = false
		_ = epollMod(sh.epFD, c.fd, syscall.EPOLLIN|epollRDHUP)
		if !c.closing && len(c.pending) > 0 {
			sh.enqueueReady(c)
		}
	}

	if events&syscall.EPOLLIN != 0 {
		if c.mode == modeRead {
			sh.readHTTP(c, now)
		} else if c.mode == modeDrainClose {
			// Drain remaining unread bytes so closing the fd does not trigger TCP RST before the peer reads the 4xx response.
			for {
				n, err := syscall.Read(c.fd, sh.scratchRd)
				if n == 0 || (err != nil && err != syscall.EAGAIN && err != syscall.EWOULDBLOCK && err != syscall.EINTR) {
					sh.destroyConn(c, false)
					return
				}
				if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
					return
				}
			}
		} else if c.mode == modeStream {
			// Check for client EOF/reset while streaming.
			var probe [64]byte
			n, err := syscall.Read(c.fd, probe[:])
			if n == 0 || (err != nil && err != syscall.EAGAIN && err != syscall.EWOULDBLOCK) {
				sh.markStreamFailed(c)
			}
		}
	}
}

func (sh *engineShard) markStreamFailed(c *shardConn) {
	if c.closing {
		return
	}
	c.closing = true
	if c.heapIdx >= 0 {
		sh.heap.remove(c)
	}
	if !c.inFlight {
		sh.destroyConn(c, true)
	}
}

func (sh *engineShard) markClose(c *shardConn) {
	if c.closing {
		return
	}
	c.closing = true
	if c.heapIdx >= 0 {
		sh.heap.remove(c)
	}
	if !c.inFlight {
		sh.destroyConn(c, c.mode == modeStream)
	}
}

func (sh *engineShard) destroyConn(c *shardConn, failedStream bool) {
	if c.fd < 0 {
		return
	}
	if c.heapIdx >= 0 {
		sh.heap.remove(c)
	}
	if c.streamOpen {
		c.streamOpen = false
		sh.activeStreams--
		sh.activeDelta--
		if failedStream {
			sh.failedDelta++
		}
	}
	if c.frames != nil {
		sh.putFrames(c.frames)
		c.frames = nil
	}
	if c.hdrBuf != nil {
		sh.putHdrBuf(c.hdrBuf)
		c.hdrBuf = nil
	}
	if c.bodyBuf != nil {
		sh.putBodyBuf(c.bodyBuf)
		c.bodyBuf = nil
	}
	c.leftover = nil
	c.pending = nil

	fd := c.fd
	c.fd = -1
	if fd < len(sh.connsByFD) && sh.connsByFD[fd] == c {
		sh.connsByFD[fd] = nil
	}
	epollDel(sh.epFD, fd)
	_ = syscall.Close(fd)

	// Swap-remove from connList.
	for i := len(sh.connList) - 1; i >= 0; i-- {
		if sh.connList[i] == c {
			last := len(sh.connList) - 1
			sh.connList[i] = sh.connList[last]
			sh.connList[last] = nil
			sh.connList = sh.connList[:last]
			break
		}
	}
}

func (sh *engineShard) readHTTP(c *shardConn, now int64) {
	c.lastActiveNs = now
	for c.mode == modeRead && !c.closing {
		// Fast path: when reading a known Content-Length body directly into c.bodyBuf.
		if c.headerDone && !c.reqChunked && c.contentLength > 0 && c.bodyRead < c.contentLength {
			rem := int(c.contentLength - c.bodyRead)
			n, err := syscall.Read(c.fd, c.bodyBuf[c.bodyRead:int(c.bodyRead)+rem])
			if n > 0 {
				c.bodyRead += int64(n)
				if c.bodyRead == c.contentLength {
					sh.finishRequest(c, c.bodyBuf[:c.contentLength], now)
					return
				}
				continue
			}
			if n == 0 {
				sh.destroyConn(c, false)
				return
			}
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				return
			}
			if err == syscall.EINTR {
				continue
			}
			sh.destroyConn(c, false)
			return
		}

		// Otherwise read into scratch buffer and feed parser.
		var chunk []byte
		if len(c.leftover) > 0 {
			chunk = c.leftover
			c.leftover = nil
		} else {
			n, err := syscall.Read(c.fd, sh.scratchRd)
			if n > 0 {
				chunk = sh.scratchRd[:n]
			} else if n == 0 {
				sh.destroyConn(c, false)
				return
			} else {
				if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
					return
				}
				if err == syscall.EINTR {
					continue
				}
				sh.destroyConn(c, false)
				return
			}
		}

		if !c.headerDone {
			if len(c.hdrBuf) == 0 {
				c.headerStartNs = now
				c.hdrBuf = sh.getHdrBuf()
			}
			const maxHeaderBytes = 64 * 1024
			if len(c.hdrBuf)+len(chunk) > maxHeaderBytes {
				sh.sendErrorClose(c, 400)
				return
			}
			c.hdrBuf = append(c.hdrBuf, chunk...)
			idx := bytes.Index(c.hdrBuf, []byte("\r\n\r\n"))
			if idx < 0 {
				continue
			}
			headerBytes := c.hdrBuf[:idx]
			rest := c.hdrBuf[idx+4:]

			status := sh.parseHTTPHeaders(c, headerBytes)
			if status != 0 {
				sh.sendErrorClose(c, status)
				return
			}
			c.headerDone = true
			c.headerStartNs = 0

			if !c.reqChunked {
				if c.contentLength <= 0 {
					if len(rest) > 0 {
						c.leftover = append([]byte(nil), rest...)
					}
					sh.putHdrBuf(c.hdrBuf)
					c.hdrBuf = nil
					sh.finishRequest(c, nil, now)
					return
				}
				c.bodyBuf = sh.getBodyBuf(int(c.contentLength))
				if len(rest) > 0 {
					take := min(len(rest), int(c.contentLength))
					copy(c.bodyBuf[:take], rest[:take])
					c.bodyRead = int64(take)
					if len(rest) > take {
						c.leftover = append([]byte(nil), rest[take:]...)
					}
				}
				sh.putHdrBuf(c.hdrBuf)
				c.hdrBuf = nil
				if c.bodyRead == c.contentLength {
					sh.finishRequest(c, c.bodyBuf[:c.contentLength], now)
					return
				}
				continue
			}

			// Chunked request body: reuse hdrBuf as raw staging buffer for remaining bytes.
			if len(rest) > 0 {
				copy(c.hdrBuf, rest)
				c.hdrBuf = c.hdrBuf[:len(rest)]
			} else {
				c.hdrBuf = c.hdrBuf[:0]
			}
			c.bodyBuf = sh.getBodyBuf(4096)[:0]
			c.chunkRem = -1
			if done, bad := sh.consumeChunkedBody(c); bad {
				sh.sendErrorClose(c, 400)
				return
			} else if done {
				body := c.bodyBuf
				sh.putHdrBuf(c.hdrBuf)
				c.hdrBuf = nil
				sh.finishRequest(c, body, now)
				return
			}
			continue
		}

		// Continuing chunked request body
		c.hdrBuf = append(c.hdrBuf, chunk...)
		if done, bad := sh.consumeChunkedBody(c); bad {
			sh.sendErrorClose(c, 400)
			return
		} else if done {
			body := c.bodyBuf
			sh.putHdrBuf(c.hdrBuf)
			c.hdrBuf = nil
			sh.finishRequest(c, body, now)
			return
		}
	}
}

// parseHTTPHeaders returns 0 on success or an HTTP status response string on error.
func (sh *engineShard) parseHTTPHeaders(c *shardConn, raw []byte) int {
	lineEnd := bytes.Index(raw, []byte("\r\n"))
	var reqLine []byte
	var rest []byte
	if lineEnd < 0 {
		reqLine = raw
	} else {
		reqLine = raw[:lineEnd]
		rest = raw[lineEnd+2:]
	}

	sp1 := bytes.IndexByte(reqLine, ' ')
	if sp1 <= 0 {
		return 400
	}
	method := reqLine[:sp1]
	rem := reqLine[sp1+1:]
	sp2 := bytes.IndexByte(rem, ' ')
	if sp2 <= 0 {
		return 400
	}
	path := rem[:sp2]
	version := rem[sp2+1:]

	if q := bytes.IndexByte(path, '?'); q >= 0 {
		path = path[:q]
	}

	if string(path) != "/v1/chat/completions" && string(path) != "/chat/completions" {
		return 404
	}
	if string(method) != "POST" {
		return 405
	}

	isHTTP10 := string(version) == "HTTP/1.0"
	c.keepAlive = !isHTTP10
	c.contentLength = 0
	c.reqChunked = false
	hasCL := false
	send100 := false

	for len(rest) > 0 {
		nl := bytes.Index(rest, []byte("\r\n"))
		var line []byte
		if nl < 0 {
			line = rest
			rest = nil
		} else {
			line = rest[:nl]
			rest = rest[nl+2:]
		}
		if len(line) == 0 {
			continue
		}
		colon := bytes.IndexByte(line, ':')
		if colon <= 0 {
			return 400
		}
		name := line[:colon]
		val := bytes.TrimSpace(line[colon+1:])

		switch len(name) {
		case 6: // Expect
			if asciiEqualFold(name, "expect") && asciiEqualFold(val, "100-continue") {
				send100 = true
			}
		case 10: // Connection
			if asciiEqualFold(name, "connection") {
				if bytesContainsFold(val, "close") {
					c.keepAlive = false
				} else if isHTTP10 && bytesContainsFold(val, "keep-alive") {
					c.keepAlive = true
				}
			}
		case 14: // Content-Length
			if asciiEqualFold(name, "content-length") {
				cl, err := parseUintBytes(val)
				if err != nil {
					return 400
				}
				if hasCL && cl != c.contentLength {
					return 400
				}
				hasCL = true
				c.contentLength = cl
			}
		case 17: // Transfer-Encoding
			if asciiEqualFold(name, "transfer-encoding") && bytesContainsFold(val, "chunked") {
				c.reqChunked = true
			}
		}
	}

	if !c.reqChunked && c.contentLength > sh.srv.config.maxBody {
		return 400
	}
	if send100 {
		_, _ = syscall.Write(c.fd, []byte(http100Cont))
	}
	return 0
}

func (sh *engineShard) consumeChunkedBody(c *shardConn) (done bool, bad bool) {
	buf := c.hdrBuf
	pos := 0
	for {
		if c.chunkRem == -1 {
			nl := bytes.Index(buf[pos:], []byte("\r\n"))
			if nl < 0 {
				break
			}
			line := buf[pos : pos+nl]
			if semi := bytes.IndexByte(line, ';'); semi >= 0 {
				line = line[:semi]
			}
			line = bytes.TrimSpace(line)
			size, err := strconv.ParseInt(string(line), 16, 64)
			if err != nil || size < 0 {
				return false, true
			}
			pos += nl + 2
			if size == 0 {
				c.chunkRem = -3 // expecting trailer termination
			} else {
				if int64(len(c.bodyBuf))+size > sh.srv.config.maxBody {
					return false, true
				}
				c.chunkRem = size
			}
		}

		if c.chunkRem == -3 {
			if pos+2 <= len(buf) && buf[pos] == '\r' && buf[pos+1] == '\n' {
				pos += 2
			} else if end := bytes.Index(buf[pos:], []byte("\r\n\r\n")); end >= 0 {
				pos += end + 4
			} else {
				break
			}
			if pos < len(buf) {
				c.leftover = append([]byte(nil), buf[pos:]...)
			}
			c.hdrBuf = c.hdrBuf[:0]
			c.chunkRem = -1
			return true, false
		}

		if c.chunkRem > 0 {
			avail := int64(len(buf) - pos)
			if avail == 0 {
				break
			}
			take := min(avail, c.chunkRem)
			c.bodyBuf = append(c.bodyBuf, buf[pos:pos+int(take)]...)
			pos += int(take)
			c.chunkRem -= take
			if c.chunkRem == 0 {
				c.chunkRem = -2 // expect \r\n after chunk data
			}
		}

		if c.chunkRem == -2 {
			if len(buf)-pos < 2 {
				break
			}
			if buf[pos] != '\r' || buf[pos+1] != '\n' {
				return false, true
			}
			pos += 2
			c.chunkRem = -1
		}
	}

	if pos > 0 {
		remaining := len(buf) - pos
		if remaining > 0 {
			copy(buf, buf[pos:])
		}
		c.hdrBuf = buf[:remaining]
	}
	return false, false
}

func (sh *engineShard) sendErrorClose(c *shardConn, code int) {
	if c.hdrBuf != nil {
		sh.putHdrBuf(c.hdrBuf)
		c.hdrBuf = nil
	}
	if c.bodyBuf != nil {
		sh.putBodyBuf(c.bodyBuf)
		c.bodyBuf = nil
	}
	c.mode = modeErrorResp
	c.keepAlive = false
	switch code {
	case 404:
		c.pending = []byte(http404Close)
	case 405:
		c.pending = []byte(http405Close)
	default:
		c.pending = []byte(http400Close)
	}
	sh.enqueuePriority(c)
}

func (sh *engineShard) finishRequest(c *shardConn, body []byte, now int64) {
	req, err := parseStreamRequest(body)
	if c.bodyBuf != nil {
		sh.putBodyBuf(c.bodyBuf)
		c.bodyBuf = nil
	}
	c.headerDone = false
	c.contentLength = 0
	c.bodyRead = 0
	c.reqChunked = false

	if err != nil || !req.stream || req.model == "" {
		sh.sendErrorClose(c, 400)
		return
	}

	sh.activeStreams++
	sh.activeDelta++
	sh.startedDelta++
	c.streamOpen = true

	id := sh.nextStreamID()
	created := sh.nowUnix(now)
	f := sh.getFrames()
	f.encodeAll(&sh.srv.templates, id, created, req.model, req.includeUsage, true, !c.keepAlive)

	c.frames = f
	c.mode = modeStream
	c.stage = stageRole
	c.sent = 0
	c.curCount = 0
	c.pending = f.role
	// Role frame (with HTTP response header) goes into high-priority queue for minimal TTFT.
	sh.enqueuePriority(c)
}

func (sh *engineShard) enqueuePriority(c *shardConn) {
	if c.inReady || c.inFlight || c.closing {
		return
	}
	c.inReady = true
	sh.prioReady = append(sh.prioReady, c)
}

func (sh *engineShard) enqueueReady(c *shardConn) {
	if c.inReady || c.inFlight || c.closing {
		return
	}
	c.inReady = true
	sh.ready = append(sh.ready, c)
}

func (sh *engineShard) hasReady() bool {
	return sh.prioHead < len(sh.prioReady) || sh.readyHead < len(sh.ready)
}

func (sh *engineShard) popDueStreams(now int64) {
	for len(sh.heap) > 0 {
		top := sh.heap[0]
		if top.dueNs > now {
			break
		}
		c := sh.heap.pop()
		if c.closing || c.inFlight {
			continue
		}
		if late := now - c.dueNs; late > 0 {
			sh.lateNanosDelta += late
		}
		count := min(sh.srv.templates.frameTokens, sh.srv.config.outputTokens-c.sent)
		c.curCount = count
		if count != sh.srv.templates.frameTokens {
			c.pending = c.frames.last
		} else {
			c.pending = c.frames.content
		}
		sh.enqueueReady(c)
	}
}

func (sh *engineShard) flushReadySends(now int64) {
	if !sh.hasReady() {
		return
	}

	// Snapshot current queue limits so frames newly chained by onSendComplete run on the next
	// loop turn after epoll_wait, preventing starvation of new accepts and HTTP requests.
	prioLimit := len(sh.prioReady)
	readyLimit := len(sh.ready)

	nextReady := func() *shardConn {
		if sh.prioHead < prioLimit {
			c := sh.prioReady[sh.prioHead]
			sh.prioReady[sh.prioHead] = nil
			sh.prioHead++
			return c
		}
		if sh.readyHead < readyLimit {
			c := sh.ready[sh.readyHead]
			sh.ready[sh.readyHead] = nil
			sh.readyHead++
			return c
		}
		return nil
	}
	compactQueues := func() {
		if sh.prioHead >= len(sh.prioReady) {
			sh.prioReady = sh.prioReady[:0]
			sh.prioHead = 0
		} else if sh.prioHead > 256 {
			rem := copy(sh.prioReady, sh.prioReady[sh.prioHead:])
			clear(sh.prioReady[rem:])
			sh.prioReady = sh.prioReady[:rem]
			sh.prioHead = 0
		}
		if sh.readyHead >= len(sh.ready) {
			sh.ready = sh.ready[:0]
			sh.readyHead = 0
		} else if sh.readyHead > 256 {
			rem := copy(sh.ready, sh.ready[sh.readyHead:])
			clear(sh.ready[rem:])
			sh.ready = sh.ready[:rem]
			sh.readyHead = 0
		}
	}

	if sh.ring == nil {
		// Fallback path: direct non-blocking syscall.Write per single frame, capped per turn.
		const maxWritesPerTurn = 512
		sent := 0
		for sent < maxWritesPerTurn {
			c := nextReady()
			if c == nil {
				break
			}
			c.inReady = false
			if c.closing || len(c.pending) == 0 {
				continue
			}
			n, err := syscall.Write(c.fd, c.pending)
			if err != nil {
				if errno, ok := err.(syscall.Errno); ok {
					sh.onSendComplete(c, -int32(errno), now)
				} else {
					sh.onSendComplete(c, -int32(syscall.EIO), now)
				}
			} else {
				sh.onSendComplete(c, int32(n), now)
			}
			sent++
		}
		compactQueues()
		return
	}

	// io_uring path: stage independent single-frame IORING_OP_SEND across connections,
	// then submit them together in one io_uring_enter syscall.
	staged := 0
	for {
		c := nextReady()
		if c == nil {
			break
		}
		c.inReady = false
		if c.closing || c.inFlight || len(c.pending) == 0 {
			continue
		}
		userData := (uint64(c.gen) << 32) | uint64(uint32(c.fd))
		if !sh.ring.enqueueSend(c.fd, c.pending, userData) {
			// SQ full: submit what we have, reap completions, then re-enqueue this connection.
			_ = sh.ring.submit(0)
			sh.reapRing(false)
			if !sh.ring.enqueueSend(c.fd, c.pending, userData) {
				// Still full (rare): wait for at least 1 completion.
				_ = sh.ring.submit(1)
				sh.reapRing(false)
				if !sh.ring.enqueueSend(c.fd, c.pending, userData) {
					sh.enqueueReady(c)
					break
				}
			}
			staged = 0
		}
		c.inFlight = true
		sh.inFlightCount++
		staged++
		if staged >= maxBatchSQEs {
			_ = sh.ring.submit(0)
			sh.reapRing(false)
			staged = 0
			// Stop after one maxBatchSQEs burst so epoll can service newly arriving requests promptly.
			break
		}
	}

	compactQueues()

	if sh.ring.pending > 0 {
		_ = sh.ring.submit(0)
		sh.reapRing(false)
	}
}

func (sh *engineShard) reapRing(allowFlush bool) {
	if sh.inFlightCount == 0 {
		return
	}
	now := sh.nowNs()
	reaped := sh.ring.reap(func(userData uint64, res int32) {
		sh.handleCQE(userData, res, now)
	})
	if reaped == 0 && allowFlush {
		// With DEFER_TASKRUN, a 0-submit GETEVENTS flushes completed task_work.
		sh.ring.flushCompletions()
		sh.ring.reap(func(userData uint64, res int32) {
			sh.handleCQE(userData, res, now)
		})
	}
}

func (sh *engineShard) handleCQE(userData uint64, res int32, now int64) {
	fd := int(uint32(userData))
	gen := uint32(userData >> 32)
	if fd < 0 || fd >= len(sh.connsByFD) {
		return
	}
	c := sh.connsByFD[fd]
	if c == nil || c.gen != gen {
		return
	}
	if c.inFlight {
		c.inFlight = false
		sh.inFlightCount--
	}
	sh.onSendComplete(c, res, now)
}

func (sh *engineShard) onSendComplete(c *shardConn, res int32, now int64) {
	if c.closing {
		sh.destroyConn(c, c.mode == modeStream)
		return
	}
	if res < 0 {
		errno := syscall.Errno(-res)
		if errno == syscall.EAGAIN || errno == syscall.EWOULDBLOCK {
			// Kernel socket send buffer full: wait for EPOLLOUT before retrying this frame.
			c.waitOut = true
			_ = epollMod(sh.epFD, c.fd, syscall.EPOLLIN|syscall.EPOLLOUT|epollRDHUP)
			return
		}
		sh.destroyConn(c, c.mode == modeStream)
		return
	}

	if int(res) < len(c.pending) {
		c.pending = c.pending[res:]
		c.waitOut = true
		_ = epollMod(sh.epFD, c.fd, syscall.EPOLLIN|syscall.EPOLLOUT|epollRDHUP)
		return
	}

	c.pending = nil
	c.lastActiveNs = now

	if c.mode == modeErrorResp {
		// Half-close write side and drain inbound buffer briefly so the peer reliably reads the 4xx status instead of RST.
		_ = syscall.Shutdown(c.fd, syscall.SHUT_WR)
		c.mode = modeDrainClose
		c.lastActiveNs = now
		for i := 0; i < 4; i++ {
			n, err := syscall.Read(c.fd, sh.scratchRd)
			if n == 0 || (err != nil && err != syscall.EAGAIN && err != syscall.EWOULDBLOCK && err != syscall.EINTR) {
				sh.destroyConn(c, false)
				return
			}
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				return
			}
		}
		return
	}

	// Stream stage transitions (strictly one SSE frame per send, never coalesced).
	switch c.stage {
	case stageRole:
		c.startNs = now + sh.srv.config.firstDelay.Nanoseconds()
		c.stage = stageContent
		sh.scheduleNextContent(c, now)

	case stageContent:
		c.sent += c.curCount
		sh.framesDelta++
		sh.tokensDelta += int64(c.curCount)
		if c.sent < sh.srv.config.outputTokens {
			sh.scheduleNextContent(c, now)
		} else {
			c.stage = stageEnd
			c.pending = c.frames.end
			sh.enqueueReady(c)
		}

	case stageEnd:
		if c.frames.hasUsage {
			c.stage = stageUsage
			c.pending = c.frames.usage
			sh.enqueueReady(c)
		} else {
			c.stage = stageDone
			c.pending = doneChunkedFrame
			sh.enqueueReady(c)
		}

	case stageUsage:
		c.stage = stageDone
		c.pending = doneChunkedFrame
		sh.enqueueReady(c)

	case stageDone:
		c.streamOpen = false
		sh.activeStreams--
		sh.activeDelta--
		sh.completedDelta++
		sh.putFrames(c.frames)
		c.frames = nil

		if !c.keepAlive || sh.stopping.Load() {
			sh.destroyConn(c, false)
			return
		}
		// Reset connection to Keep-Alive read mode for next request.
		c.mode = modeRead
		c.headerDone = false
		c.contentLength = 0
		c.bodyRead = 0
		c.reqChunked = false
		c.chunkRem = -1
		if len(c.leftover) > 0 {
			sh.readHTTP(c, now)
		}
	}
}

func (sh *engineShard) scheduleNextContent(c *shardConn, now int64) {
	count := min(sh.srv.templates.frameTokens, sh.srv.config.outputTokens-c.sent)
	offsetNs := int64(float64(time.Second) * float64(c.sent+count) / sh.srv.config.rate)
	c.dueNs = c.startNs + offsetNs
	if c.dueNs <= now {
		if late := now - c.dueNs; late > 0 {
			sh.lateNanosDelta += late
		}
		c.curCount = count
		if count != sh.srv.templates.frameTokens {
			c.pending = c.frames.last
		} else {
			c.pending = c.frames.content
		}
		sh.enqueueReady(c)
		return
	}
	sh.heap.push(c)
}

func (sh *engineShard) flushStats() {
	if sh.activeDelta != 0 {
		active := sh.srv.active.Add(sh.activeDelta)
		sh.activeDelta = 0
		for old := sh.srv.peak.Load(); active > old && !sh.srv.peak.CompareAndSwap(old, active); old = sh.srv.peak.Load() {
		}
	}
	if sh.startedDelta != 0 {
		sh.srv.started.Add(sh.startedDelta)
		sh.startedDelta = 0
	}
	if sh.completedDelta != 0 {
		sh.srv.completed.Add(sh.completedDelta)
		sh.completedDelta = 0
	}
	if sh.failedDelta != 0 {
		sh.srv.failed.Add(sh.failedDelta)
		sh.failedDelta = 0
	}
	if sh.framesDelta != 0 {
		sh.srv.frames.Add(sh.framesDelta)
		sh.framesDelta = 0
	}
	if sh.tokensDelta != 0 {
		sh.srv.tokens.Add(sh.tokensDelta)
		sh.tokensDelta = 0
	}
	if sh.lateNanosDelta != 0 {
		sh.srv.lateNanos.Add(sh.lateNanosDelta)
		sh.lateNanosDelta = 0
	}
}

func (sh *engineShard) sweepTimeouts(now int64) {
	hdrLimit := readHeaderTimeout.Nanoseconds()
	idleLimit := idleKeepAlive.Nanoseconds()
	drainLimit := int64(250 * time.Millisecond)
	for i := len(sh.connList) - 1; i >= 0; i-- {
		c := sh.connList[i]
		if c.inFlight {
			continue
		}
		if c.mode == modeDrainClose {
			if now-c.lastActiveNs > drainLimit {
				sh.destroyConn(c, false)
			}
			continue
		}
		if c.mode != modeRead {
			continue
		}
		if c.headerStartNs != 0 && now-c.headerStartNs > hdrLimit {
			sh.destroyConn(c, false)
			continue
		}
		if c.headerStartNs == 0 && !c.headerDone && now-c.lastActiveNs > idleLimit {
			sh.destroyConn(c, false)
		}
	}
}

func (sh *engineShard) cleanupAll() {
	// Drain any in-flight io_uring completions before freeing buffers/fds.
	if sh.ring != nil && sh.inFlightCount > 0 {
		_ = sh.ring.submit(0)
		sh.reapRing(false)
	}
	for i := len(sh.connList) - 1; i >= 0; i-- {
		c := sh.connList[i]
		sh.destroyConn(c, c.mode == modeStream)
	}
	sh.flushStats()
	if sh.ring != nil {
		sh.ring.close()
		sh.ring = nil
	}
	if sh.listenFD >= 0 {
		_ = syscall.Close(sh.listenFD)
		sh.listenFD = -1
	}
	if sh.wakeFD >= 0 {
		_ = syscall.Close(sh.wakeFD)
		sh.wakeFD = -1
	}
	if sh.epFD >= 0 {
		_ = syscall.Close(sh.epFD)
		sh.epFD = -1
	}
}

func (sh *engineShard) getFrames() *streamFrames {
	n := len(sh.framePool)
	if n > 0 {
		f := sh.framePool[n-1]
		sh.framePool[n-1] = nil
		sh.framePool = sh.framePool[:n-1]
		return f
	}
	return &streamFrames{}
}

func (sh *engineShard) putFrames(f *streamFrames) {
	if len(sh.framePool) < 4096 {
		sh.framePool = append(sh.framePool, f)
	}
}

func (sh *engineShard) getHdrBuf() []byte {
	n := len(sh.hdrPool)
	if n > 0 {
		b := sh.hdrPool[n-1]
		sh.hdrPool[n-1] = nil
		sh.hdrPool = sh.hdrPool[:n-1]
		return b[:0]
	}
	return make([]byte, 0, 4096)
}

func (sh *engineShard) putHdrBuf(b []byte) {
	if cap(b) <= 64*1024 && len(sh.hdrPool) < 512 {
		sh.hdrPool = append(sh.hdrPool, b[:0])
	}
}

func (sh *engineShard) getBodyBuf(size int) []byte {
	n := len(sh.bodyPool)
	for i := n - 1; i >= 0; i-- {
		if cap(sh.bodyPool[i]) >= size {
			b := sh.bodyPool[i]
			sh.bodyPool[i] = sh.bodyPool[n-1]
			sh.bodyPool[n-1] = nil
			sh.bodyPool = sh.bodyPool[:n-1]
			return b[:size]
		}
	}
	return make([]byte, size)
}

func (sh *engineShard) putBodyBuf(b []byte) {
	// Keep up to 64 pooled large request buffers per shard to cap idle memory while avoiding reallocations.
	if len(sh.bodyPool) < 64 && cap(b) <= 2<<20 {
		sh.bodyPool = append(sh.bodyPool, b[:0])
	}
}

func asciiEqualFold(b []byte, lower string) bool {
	if len(b) != len(lower) {
		return false
	}
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

func bytesContainsFold(haystack []byte, lowerNeedle string) bool {
	if len(lowerNeedle) > len(haystack) {
		return false
	}
	if len(haystack) == len(lowerNeedle) {
		return asciiEqualFold(haystack, lowerNeedle)
	}
	return strings.Contains(strings.ToLower(string(haystack)), lowerNeedle)
}

func parseUintBytes(b []byte) (int64, error) {
	if len(b) == 0 {
		return 0, errors.New("empty")
	}
	var v int64
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, errors.New("non-digit")
		}
		if v > (1<<62)/10 {
			return 0, errors.New("overflow")
		}
		v = v*10 + int64(c-'0')
	}
	return v, nil
}
