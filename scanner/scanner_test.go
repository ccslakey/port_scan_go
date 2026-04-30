package scanner

import (
	"fmt"
	"net"
	"testing"
	"time"
)

// startEchoServer opens a TCP listener on a random port and returns its port
// number plus a cleanup function. Use it to simulate an open port in tests.
func startEchoServer(t *testing.T) (port int, cleanup func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("could not start echo server: %v", err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return // listener closed
			}
			conn.Close()
		}
	}()
	return port, func() { ln.Close() }
}

// startBannerServer opens a TCP listener that writes banner to every
// connection immediately on accept, then closes it.
func startBannerServer(t *testing.T, banner string) (port int, cleanup func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("could not start banner server: %v", err)
	}
	port = ln.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Write([]byte(banner))
			conn.Close()
		}
	}()
	return port, func() { ln.Close() }
}

// TestProbePort_Open verifies that probePort returns Open=true when
// something is actually listening on the target port.
func TestProbePort_Open(t *testing.T) {
	port, cleanup := startEchoServer(t)
	defer cleanup()

	result := probePort("127.0.0.1", port, time.Second, false, 0)

	if !result.Open {
		t.Errorf("expected port %d to be open", port)
	}
	if result.Err != nil {
		t.Errorf("expected no err, got %v", result.Err)
	}
	if result.Port != port {
		t.Errorf("expected port %d, got %d", port, result.Port)
	}
	if result.Latency <= 0 {
		t.Error("expected positive latency")
	}
}

// TestProbePort_Closed verifies that probePort returns Open=false when
// nothing is listening on the port.
func TestProbePort_Closed(t *testing.T) {
	result := probePort("127.0.0.1", 1, 200*time.Millisecond, false, 0)

	if result.Open {
		t.Errorf("expected port %d to be closed", result.Port)
	}
	if result.Err == nil {
		t.Error("expected an err, got nil")
	}
}

// TestProbePort_GrabsBanner verifies that probePort populates Banner when
// grabBanners is true and the server sends data on connect.
func TestProbePort_GrabsBanner(t *testing.T) {
	const expected = "SSH-2.0-TestServer"
	port, cleanup := startBannerServer(t, expected)
	defer cleanup()

	result := probePort("127.0.0.1", port, time.Second, true, time.Second)

	if result.Banner != expected {
		t.Errorf("expected banner %q, got %q", expected, result.Banner)
	}
}

// TestProbePort_NoBannerWhenDisabled verifies that Banner is empty when
// grabBanners is false, even if the server would send one.
func TestProbePort_NoBannerWhenDisabled(t *testing.T) {
	port, cleanup := startBannerServer(t, "SSH-2.0-TestServer")
	defer cleanup()

	result := probePort("127.0.0.1", port, time.Second, false, 0)

	if result.Banner != "" {
		t.Errorf("expected empty banner, got %q", result.Banner)
	}
}

// TestGrabBanner_ReturnsBanner verifies that grabBanner reads what the server sends.
func TestGrabBanner_ReturnsBanner(t *testing.T) {
	const expected = "FTP-Server-Ready"
	port, cleanup := startBannerServer(t, expected)
	defer cleanup()

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", func() string {
		// inline port-to-string since net.JoinHostPort needs a string
		return net.JoinHostPort("127.0.0.1", itoa(port))[len("127.0.0.1:"):]
	}()))
	if err != nil {
		t.Fatalf("could not connect: %v", err)
	}
	defer conn.Close()

	banner := grabBanner(conn, time.Second)
	if banner != expected {
		t.Errorf("expected %q, got %q", expected, banner)
	}
}

// TestGrabBanner_Timeout verifies that grabBanner returns an empty string
// when the server never sends data (it should not block past bannerTimeout).
func TestGrabBanner_Timeout(t *testing.T) {
	port, cleanup := startEchoServer(t) // echo server closes without sending anything
	defer cleanup()

	conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", itoa(port)))
	if err != nil {
		t.Fatalf("could not connect: %v", err)
	}
	defer conn.Close()

	start := time.Now()
	banner := grabBanner(conn, 100*time.Millisecond)
	elapsed := time.Since(start)

	if banner != "" {
		t.Errorf("expected empty banner, got %q", banner)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("grabBanner blocked too long: %v", elapsed)
	}
}

// TestWorker_ProducesResultForEveryJob verifies that worker sends exactly one
// ScanResult per port number received, and exits when the jobs channel closes.
func TestWorker_ProducesResultForEveryJob(t *testing.T) {
	jobs := make(chan int, 3)
	results := make(chan ScanResult, 3)

	jobs <- 1
	jobs <- 2
	jobs <- 3
	close(jobs)

	worker("127.0.0.1", jobs, results, 100*time.Millisecond, false, 0)

	if len(results) != 3 {
		t.Errorf("expected 3 results, got %v", len(results))
	}
}

// TestWorker_OpenPortResult verifies that worker correctly forwards an
// Open=true result when the target port is actually listening.
func TestWorker_OpenPortResult(t *testing.T) {
	port, cleanup := startEchoServer(t)
	defer cleanup()

	jobs := make(chan int, 1)
	results := make(chan ScanResult, 1)

	jobs <- port
	close(jobs)

	worker("127.0.0.1", jobs, results, time.Second, false, 0)

	result := <-results
	if !result.Open {
		t.Error("Worker result not open")
	}
	if result.Port != port {
		t.Error("Worker result has the wrong port")
	}
}

// TestWorker_ExitsOnClosedChannel verifies that worker does not block forever
// when jobs is closed with no items — important for deadlock detection.
func TestWorker_ExitsOnClosedChannel(t *testing.T) {
	jobs := make(chan int)
	results := make(chan ScanResult, 1)

	close(jobs)

	done := make(chan struct{})
	go func() {
		worker("127.0.0.1", jobs, results, 100*time.Millisecond, false, 0)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Error("worker deadlocked: did not exit after jobs channel was closed")
	}
}

// TestScanner_Scan verifies that Scan finds the open port within a range.
func TestScanner_Scan(t *testing.T) {
	port, cleanup := startEchoServer(t)
	defer cleanup()

	s := NewScanner(500*time.Millisecond, 50, false)
	results := s.Scan("127.0.0.1", port, port)

	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	}
	if !results[0].Open {
		t.Error("expected first result to be open")
	}
}

// TestScanner_WorkerCount verifies the scanner completes a range scan
// without deadlocking or panicking.
func TestScanner_WorkerCount(t *testing.T) {
	s := NewScanner(100*time.Millisecond, 10, false)
	results := s.Scan("127.0.0.1", 1, 50)

	if len(results) != 50 {
		t.Errorf("expected 50 results, got %d", len(results))
	}
}

// TestScanner_BannerGrabbing verifies that Scan populates Banner on open
// ports when GrabBanners is enabled.
func TestScanner_BannerGrabbing(t *testing.T) {
	const expected = "SSH-2.0-TestServer"
	port, cleanup := startBannerServer(t, expected)
	defer cleanup()

	s := NewScanner(500*time.Millisecond, 10, true)
	results := s.Scan("127.0.0.1", port, port)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Banner != expected {
		t.Errorf("expected banner %q, got %q", expected, results[0].Banner)
	}
}

// itoa converts an int to a string — avoids importing strconv in tests.
func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}
