package scanner

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// ScanResult holds the outcome of a single port probe.
type ScanResult struct {
	Port    int
	Open    bool
	Latency time.Duration
	Err     error
	// Banner is the first bytes the service sent after connection, if any.
	// Empty string means no banner was grabbed (either disabled or nothing sent).
	Banner string
}

// Scanner controls how probes are sent.
type Scanner struct {
	Timeout       time.Duration
	Workers       int
	GrabBanners   bool
	BannerTimeout time.Duration
}

// NewScanner returns a Scanner with the given timeout, worker count, and
// optional banner grabbing. When grabBanners is true, open ports get a
// 2-second read attempt to capture the service's opening message.
func NewScanner(timeout time.Duration, workers int, grabBanners bool) *Scanner {
	return &Scanner{
		Timeout:       timeout,
		Workers:       workers,
		GrabBanners:   grabBanners,
		BannerTimeout: 2 * time.Second,
	}
}

// Scan probes every port in [startPort, endPort] on host concurrently.
// It fans out work across s.Workers goroutines and collects all results
// before returning. The returned slice is in no guaranteed order.
func (s *Scanner) Scan(host string, startPort, endPort int) []ScanResult {
	portCap := endPort - startPort + 1
	jobs := make(chan int, portCap)
	results := make(chan ScanResult, portCap)

	var wg sync.WaitGroup
	for range s.Workers {
		wg.Go(func() {
			worker(host, jobs, results, s.Timeout, s.GrabBanners, s.BannerTimeout)
		})
	}

	for i := startPort; i <= endPort; i++ {
		jobs <- i
	}
	close(jobs)

	wg.Wait()
	close(results)

	var scanRes []ScanResult
	for result := range results {
		scanRes = append(scanRes, result)
	}
	return scanRes
}

func worker(host string, jobs <-chan int, results chan<- ScanResult, timeout time.Duration, grabBanners bool, bannerTimeout time.Duration) {
	for jobPort := range jobs {
		results <- probePort(host, jobPort, timeout, grabBanners, bannerTimeout)
	}
}

func probePort(host string, port int, timeout time.Duration, grabBanners bool, bannerTimeout time.Duration) ScanResult {
	start := time.Now()
	address := net.JoinHostPort(host, fmt.Sprintf("%d", port))

	conn, err := net.DialTimeout("tcp", address, timeout)
	latency := time.Since(start)

	if err != nil {
		return ScanResult{Err: err, Port: port, Latency: latency}
	}
	defer conn.Close()

	var banner string
	if grabBanners {
		banner = grabBanner(conn, bannerTimeout)
	}

	return ScanResult{
		Port:    port,
		Open:    true,
		Latency: latency,
		Banner:  banner,
	}
}

// grabBanner reads the opening bytes a service sends after connection.
// Many protocols (SSH, FTP, SMTP) immediately announce themselves with a
// version string. Returns empty string if nothing arrived within bannerTimeout.
func grabBanner(conn net.Conn, bannerTimeout time.Duration) string {
	conn.SetReadDeadline(time.Now().Add(bannerTimeout))
	buf := make([]byte, 1024)
	n, _ := conn.Read(buf)
	return strings.TrimSpace(string(buf[:n]))
}
