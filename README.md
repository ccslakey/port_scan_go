# port_scan_go

A concurrent TCP port scanner written in Go. Uses a configurable worker pool to fan out connection attempts across a port range and optionally grab service banners from open ports.

## How it works

- A fixed pool of goroutines (workers) reads port numbers from a shared jobs channel
- Each worker calls `net.DialTimeout` to attempt a TCP connection
- If a port is open and `--banners` is enabled, the scanner reads the first bytes the service sends (the banner) before closing the connection
- All results are collected and summarised after the scan completes

## Build

```bash
go build -o port_scan .
```

Or run directly without building:

```bash
go run . [flags] <host> <startPort> <endPort>
```

## Usage

```
port_scan [flags] <host> <startPort> <endPort>
```

### Flags

| Flag | Default | Description |
|---|---|---|
| `-timeout` | `500ms` | Connection timeout per port |
| `-workers` | `100` | Number of concurrent goroutines |
| `-banners` | `false` | Grab service banners from open ports |
| `-banner-timeout` | `2s` | How long to wait for a banner response |

### Examples

Scan the first 1024 ports on a host:
```bash
go run . scanme.nmap.org 1 1024
```

Faster scan with a lower timeout:
```bash
go run . -timeout 150ms -workers 200 scanme.nmap.org 1 9999
```

Scan with banner grabbing enabled:
```bash
go run . -banners scanme.nmap.org 20 25
```

Scan with a custom banner timeout:
```bash
go run . -banners -banner-timeout 3s scanme.nmap.org 1 1024
```

### Example output

```
Port 22 is open: latency 18.4ms | banner: "SSH-2.0-OpenSSH_6.6.1p1"
Port 80 is open: latency 19.1ms
scan complete in 8.2s
out of 1024 results 1022 failed for a success rate of 0.2%
```

## Run tests

```bash
go test ./scanner/
```

Verbose output:
```bash
go test ./scanner/ -v
```

Run a specific test:
```bash
go test ./scanner/ -v -run TestProbePort_GrabsBanner
```

## Project structure

```
port_scan_go/
├── main.go              # CLI entry point, flag parsing, output
└── scanner/
    ├── scanner.go       # Scanner, worker pool, probePort, grabBanner
    └── scanner_test.go  # Unit tests for all scanner internals
```
