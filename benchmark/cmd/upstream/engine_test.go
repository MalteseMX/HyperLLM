//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestIOUringBatchSend(t *testing.T) {
	ring, err := newIOUringSender(64)
	if err != nil {
		t.Skipf("io_uring unavailable in this environment: %v", err)
	}
	defer ring.close()

	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_NONBLOCK|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fds[0])
	defer syscall.Close(fds[1])

	msgs := [][]byte{
		[]byte("frame-one\n"),
		[]byte("frame-two\n"),
		[]byte("frame-three\n"),
	}
	for i, m := range msgs {
		if !ring.enqueueSend(fds[0], m, uint64(i+1)) {
			t.Fatalf("enqueueSend failed at %d", i)
		}
	}
	if err := ring.submit(uint32(len(msgs))); err != nil {
		t.Fatalf("submit failed: %v", err)
	}
	reaped := 0
	ring.reap(func(userData uint64, res int32) {
		idx := int(userData - 1)
		if res != int32(len(msgs[idx])) {
			t.Fatalf("cqe %d res=%d want=%d", idx, res, len(msgs[idx]))
		}
		reaped++
	})
	if reaped != len(msgs) {
		t.Fatalf("reaped=%d want=%d", reaped, len(msgs))
	}

	buf := make([]byte, 128)
	n, err := syscall.Read(fds[1], buf)
	if err != nil {
		t.Fatal(err)
	}
	want := "frame-one\nframe-two\nframe-three\n"
	if string(buf[:n]) != want {
		t.Fatalf("got %q want %q", string(buf[:n]), want)
	}
}

func TestNativeEngineEndToEnd(t *testing.T) {
	for _, useRing := range []bool{true, false} {
		name := "write"
		if useRing {
			name = "io_uring"
		}
		t.Run(name, func(t *testing.T) {
			s := &server{
				config: config{
					listen:         "127.0.0.1:0",
					inputTokens:    12,
					outputTokens:   7,
					tokensPerFrame: 5,
					rate:           100000,
					firstDelay:     0,
					reportInterval: time.Hour,
					maxBody:        1 << 20,
					shards:         2,
					ioUring:        useRing,
				},
			}
			s.ensureTemplates()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			eng, err := startNativeEngine(ctx, s)
			if err != nil {
				t.Fatalf("startNativeEngine: %v", err)
			}
			defer func() {
				cancel()
				shutdownCtx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer scancel()
				eng.shutdown(shutdownCtx)
			}()

			baseURL := "http://" + eng.addr

			// 1. Verify raw HTTP/1.1 chunked framing: every SSE frame must be its own separate HTTP chunk (no coalescing).
			t.Run("SingleFramePerHTTPChunk", func(t *testing.T) {
				conn, err := net.DialTimeout("tcp", eng.addr, 2*time.Second)
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				body := `{"model":"a\"b","stream":true,"stream_options":{"include_usage":true}}`
				req := fmt.Sprintf("POST /v1/chat/completions HTTP/1.1\r\nHost: localhost\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
				if _, err := conn.Write([]byte(req)); err != nil {
					t.Fatal(err)
				}
				br := bufio.NewReader(conn)
				statusLine, err := br.ReadString('\n')
				if err != nil || !strings.HasPrefix(statusLine, "HTTP/1.1 200 OK") {
					t.Fatalf("status=%q err=%v", statusLine, err)
				}
				for {
					line, err := br.ReadString('\n')
					if err != nil {
						t.Fatal(err)
					}
					if line == "\r\n" {
						break
					}
				}
				var rawChunks []string
				for {
					sizeLine, err := br.ReadString('\n')
					if err != nil {
						t.Fatal(err)
					}
					var sz int
					if _, err := fmt.Sscanf(strings.TrimSpace(sizeLine), "%x", &sz); err != nil {
						t.Fatalf("bad chunk size %q: %v", sizeLine, err)
					}
					if sz == 0 {
						break
					}
					data := make([]byte, sz)
					if _, err := io.ReadFull(br, data); err != nil {
						t.Fatal(err)
					}
					crlf := make([]byte, 2)
					if _, err := io.ReadFull(br, crlf); err != nil || string(crlf) != "\r\n" {
						t.Fatalf("missing chunk CRLF: %q err=%v", crlf, err)
					}
					rawChunks = append(rawChunks, string(data))
				}
				// Expect 6 distinct HTTP chunks: role + 2 content (5 + 2 remainder) + stop + usage + [DONE]
				if len(rawChunks) != 6 {
					t.Fatalf("expected 6 separate chunks (no coalescing), got %d: %q", len(rawChunks), rawChunks)
				}
				for i, ch := range rawChunks {
					if strings.Count(ch, "data: ") != 1 || !strings.HasSuffix(ch, "\n\n") {
						t.Fatalf("chunk %d is not a single SSE frame: %q", i, ch)
					}
				}
				if rawChunks[5] != "data: [DONE]\n\n" {
					t.Fatalf("last chunk = %q", rawChunks[5])
				}
			})

			// 2. Keep-Alive connection reuse + large 400KB request body + /chat/completions route.
			t.Run("KeepAliveAndLargeBody", func(t *testing.T) {
				tr := &http.Transport{MaxIdleConnsPerHost: 1, MaxConnsPerHost: 1}
				defer tr.CloseIdleConnections()
				client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
				largeBody := fmt.Sprintf(`{"model":"bench","messages":[{"role":"user","content":"%s"}],"stream":true,"stream_options":{"include_usage":true}}`, strings.Repeat("x", 400000))
				for iter := 0; iter < 3; iter++ {
					path := "/v1/chat/completions"
					if iter == 1 {
						path = "/chat/completions"
					}
					resp, err := client.Post(baseURL+path, "application/json", strings.NewReader(largeBody))
					if err != nil {
						t.Fatalf("iter %d: %v", iter, err)
					}
					if resp.StatusCode != 200 {
						t.Fatalf("iter %d status=%d", iter, resp.StatusCode)
					}
					raw, err := io.ReadAll(resp.Body)
					resp.Body.Close()
					if err != nil {
						t.Fatalf("iter %d read: %v", iter, err)
					}
					if !bytes.Contains(raw, []byte(`"word word word word word "`)) || !bytes.Contains(raw, []byte(`"word word "`)) || !bytes.Contains(raw, []byte(`"total_tokens":19`)) || !bytes.Contains(raw, []byte("data: [DONE]\n\n")) {
						t.Fatalf("iter %d unexpected body: %s", iter, raw)
					}
				}
			})

			// 3. Chunked request body + Expect: 100-continue.
			t.Run("ChunkedRequestBody", func(t *testing.T) {
				conn, err := net.DialTimeout("tcp", eng.addr, 2*time.Second)
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				part1 := `{"model":"chunked-m",`
				part2 := `"stream":true}`
				rawReq := fmt.Sprintf(
					"POST /v1/chat/completions HTTP/1.1\r\nHost: localhost\r\nTransfer-Encoding: chunked\r\nConnection: close\r\n\r\n%x\r\n%s\r\n%x\r\n%s\r\n0\r\n\r\n",
					len(part1), part1, len(part2), part2,
				)
				if _, err := conn.Write([]byte(rawReq)); err != nil {
					t.Fatal(err)
				}
				resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				if resp.StatusCode != 200 {
					t.Fatalf("chunked req status=%d", resp.StatusCode)
				}
				body, err := io.ReadAll(resp.Body)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Contains(body, []byte(`"model":"chunked-m"`)) || !bytes.Contains(body, []byte("data: [DONE]\n\n")) {
					t.Fatalf("unexpected chunked response: %s", body)
				}
			})

			// 4. Error responses: 405, 404, 400 (stream:false), 400 (oversized).
			t.Run("ErrorResponses", func(t *testing.T) {
				client := &http.Client{Timeout: 5 * time.Second}
				resp, err := client.Get(baseURL + "/v1/chat/completions")
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != 405 {
					t.Fatalf("GET status=%d want 405", resp.StatusCode)
				}

				resp, err = client.Post(baseURL+"/unknown", "application/json", strings.NewReader(`{}`))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != 404 {
					t.Fatalf("unknown path status=%d want 404", resp.StatusCode)
				}

				resp, err = client.Post(baseURL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"m","stream":false}`))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != 400 {
					t.Fatalf("stream=false status=%d want 400", resp.StatusCode)
				}

				oversized := strings.Repeat("x", (1<<20)+10)
				resp, err = client.Post(baseURL+"/v1/chat/completions", "application/json", strings.NewReader(oversized))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != 400 {
					t.Fatalf("oversized status=%d want 400", resp.StatusCode)
				}
			})
		})
	}
}

func TestNativeEngineClientDisconnect(t *testing.T) {
	s := &server{
		config: config{
			listen:         "127.0.0.1:0",
			inputTokens:    10,
			outputTokens:   1000,
			tokensPerFrame: 5,
			rate:           20, // slow stream so client disconnects mid-stream
			reportInterval: time.Hour,
			maxBody:        4096,
			shards:         1,
			ioUring:        true,
		},
	}
	s.ensureTemplates()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	eng, err := startNativeEngine(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		shutdownCtx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer scancel()
		eng.shutdown(shutdownCtx)
	}()

	conn, err := net.DialTimeout("tcp", eng.addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"model":"slow","stream":true}`
	req := fmt.Sprintf("POST /v1/chat/completions HTTP/1.1\r\nHost: localhost\r\nContent-Length: %d\r\n\r\n%s", len(body), body)
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatal(err)
	}
	// Read role frame, then abruptly close TCP connection.
	buf := make([]byte, 512)
	if _, err := conn.Read(buf); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if s.failed.Load() >= 1 && s.active.Load() == 0 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("disconnect not cleaned up: active=%d failed=%d", s.active.Load(), s.failed.Load())
}
