package main

import (
	"flag"
	"fmt"
	"os"
	"port_scan_go/scanner"
	"strconv"
	"time"
)

func main() {
	// Define flags. flag.Duration/Int/Bool register the flag and return a pointer
	// to the value that gets populated when flag.Parse() is called.
	timeout := flag.Duration("timeout", 500*time.Millisecond, "connection timeout per port")
	workers := flag.Int("workers", 100, "number of concurrent workers")
	banners := flag.Bool("banners", false, "attempt to grab service banners from open ports")
	bannerTimeout := flag.Duration("banner-timeout", 2*time.Second, "how long to wait for a banner response")

	// flag.Parse() processes os.Args, populating the flag pointers above.
	// Anything left in os.Args after the flags are consumed is available via
	// flag.Args() as a []string of positional arguments.
	flag.Parse()

	// Expected positional args after flags: <host> <startPort> <endPort>
	// e.g. ./port_scan_go -timeout 200ms -workers 50 scanme.nmap.org 1 1024
	if flag.NArg() != 3 {
		fmt.Fprintf(os.Stderr, "usage: %s [flags] <host> <startPort> <endPort>\n", os.Args[0])
		flag.PrintDefaults()
		os.Exit(1)
	}

	host := flag.Arg(0)

	// TODO: parse flag.Arg(1) and flag.Arg(2) into ints using strconv.Atoi;
	//       print an error and exit if either fails (same pattern as before,
	//       but now pulling from flag.Arg instead of os.Args)
	startPort, startPortErr := strconv.Atoi(flag.Arg(1))
	endPort, endPortErr := strconv.Atoi(flag.Arg(2))

	if startPortErr != nil {
		fmt.Fprintf(os.Stderr, "invalid start port: %v\n", flag.Arg(1))
		os.Exit(1)
	}
	if endPortErr != nil {
		fmt.Fprintf(os.Stderr, "invalid end port: %v\n", flag.Arg(2))
		os.Exit(1)
	}

	s := scanner.NewScanner(*timeout, *workers, *banners)
	s.BannerTimeout = *bannerTimeout

	startProfiler := time.Now()
	results := s.Scan(host, startPort, endPort)

	var failCount int
	totalCount := len(results)
	for _, r := range results {
		if r.Err != nil {
			failCount++
		} else {
			if r.Banner != "" {
				fmt.Printf("Port %v is open: latency %v | banner: %q\n", r.Port, r.Latency, r.Banner)
			} else {
				fmt.Printf("Port %v is open: latency %v\n", r.Port, r.Latency)
			}
		}
	}

	elapsed := time.Since(startProfiler)
	successRate := float64(totalCount-failCount) / float64(totalCount) * 100
	fmt.Printf("scan complete in %v\n", elapsed)
	fmt.Printf("out of %v results %v failed for a success rate of %.1f%%\n", totalCount, failCount, successRate)
}
