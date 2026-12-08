# Gork

[![Go Report Card](https://goreportcard.com/badge/gork)](https://goreportcard.com/report/gork)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go)](https://golang.org)

**Gork** is a fast, `wrk`-style HTTP/HTTPS benchmarking tool written in Go. It helps you test how much traffic your API can handle, find slow spots, and check performance goals in CI/CD.

---

## Key Features

- **Fast & Connection-Friendly**: Reuses Keep-Alive connections (HTTP/1.1 and HTTP/2) so you don't run out of sockets.
- **Live Progress Ticker**: Shows real-time connections, requests, RPS, and errors every 500ms while the test runs (automatically hidden when `--json` is used).
- **Automated Bottleneck Diagnosis**: Tells you why requests are slow — Backend (TTFB), Network/TLS Handshake, DNS, Large Payloads, or High Error Rate.
- **CI/CD SLA Gating (`--thresholds`)**: Set pass/fail rules (like `p95<150ms, error-rate<1.0, rps>1000`). Exits with code `1` if any rule fails.
- **Traffic Ramping & Stages**: Ramp load up/down smoothly (`--ramp-up`, `--ramp-down`) or define custom multi-stage profiles (`--stages`).
- **Breakpoint Testing (`--step-load`)**: Automatically increases connections step by step until latency or error rate crosses your limit.
- **Detailed Timing Breakdown**: Splits each request into DNS, TCP, TLS, TTFB, and Content Download.
- **Terminal & JSON Output**: Clean terminal summary or machine-readable JSON (`--json`, `-o`).

---

## Installation

### Build from Source (Go 1.23+)

```bash
git clone https://github.com/WebProject05/Gork
cd gork
go build -o gork cmd/gork/main.go
```

Or using `make`:

```bash
make build
```

Or with `go install`:

```bash
go install ./cmd/gork
```

---

## Common Commands

### 1. Basic Benchmark
Run a 10-second test with 50 connections and 2 worker threads:

```bash
gork -c 50 -t 2 -d 10s https://api.example.com/health
```

### 2. CI/CD SLA Check (`--thresholds`)
Fail the command (exit code `1`) if P95 latency, error rate, or RPS misses your target:

```bash
gork -c 50 -d 20s --thresholds "p95<150ms, error-rate<1.0, rps>1000" https://api.example.com/health
```

Supported threshold metrics:
- **Durations**: `p50`, `p75`, `p90`, `p95`, `p99`, `p99.9`, `avg`, `max`
- **Rates (%)**: `error-rate`, `success-rate`
- **Throughput**: `rps`
- **Operators**: `<`, `<=`, `>`, `>=`

### 3. Smooth Ramp Up & Down
Ramp from 1 to 50 connections over 10s, hold for 30s, then ramp down over 5s:

```bash
gork -c 50 --ramp-up 10s -d 30s --ramp-down 5s https://api.example.com/items
```

### 4. Multi-Stage Traffic Profile
Define custom traffic stages:

```bash
gork --stages "10s:10->50, 30s:50, 10s:50->0" https://api.example.com
```

### 5. Find the Server Breaking Point
Increase connections by 10 every 5s until P95 latency exceeds 200ms or error rate exceeds 1%:

```bash
gork --step-load --step-conns 10 --step-duration 5s --max-latency 200ms --max-error-rate 1.0 https://api.example.com
```

### 6. POST Request with JSON Body
Send a `POST` request with headers and an inline body (or use `--body-file ./payload.json`):

```bash
gork -c 100 -d 30s -X POST \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer my-token" \
  -b '{"action":"ping"}' \
  https://api.example.com/v1/events
```

### 7. Rate Limit & Warmup
Warm up for 3s, then send 1,000 requests/sec for 1 minute:

```bash
gork -c 50 -d 1m -w 3s -r 1000 https://api.example.com/search
```

### 8. Save JSON Report
Save results as JSON for dashboards or CI artifacts:

```bash
gork -c 50 -d 20s --json -o benchmark_results.json https://api.example.com
```

### 9. Local HTTPS (Self-Signed Certs)
Skip TLS certificate checks during local testing:

```bash
gork -k -c 20 -d 15s https://localhost:8443/test
```

---

## CLI Flags

```text
gork [options] <url>
```

| Flag | Short | Default | Description |
| :--- | :--- | :--- | :--- |
| `--connections` | `-c` | `10` | Concurrent HTTP connections |
| `--threads` | `-t` | `2` | Worker threads |
| `--duration` | `-d` | `10s` | Test duration (`10s`, `1m`, etc.) |
| `--warmup` | `-w` | `0s` | Warmup time before recording metrics |
| `--rate` | `-r` | `0` | Target requests/sec (`0` = unlimited) |
| `--ramp-up` | | `0s` | Ramp-up time from 1 to `-c` connections |
| `--ramp-down` | | `0s` | Ramp-down time from `-c` to 1 connection |
| `--stages` | | `""` | Custom stage list (`10s:10->50, 30s:50`) |
| `--step-load` | | `false` | Enable automatic breakpoint testing |
| `--step-conns` | | `10` | Connections added per step |
| `--step-duration` | | `5s` | Time held per step |
| `--max-latency` | | `500ms` | Breakpoint P95 latency limit |
| `--max-error-rate` | | `1.0` | Breakpoint error rate limit (%) |
| `--max-conns` | | `1000` | Max connections for step-load |
| `--method` | `-X` | `"GET"` | HTTP method |
| `--header` | `-H` | `[]` | HTTP header `'Key: Value'` (repeatable) |
| `--body` | `-b` | `""` | Inline request body |
| `--body-file` | | `""` | File path for request body |
| `--timeout` | | `5s` | Per-request timeout |
| `--insecure` | `-k` | `false` | Skip TLS verification |
| `--no-keepalive` | | `false` | Disable Keep-Alive connection reuse |
| `--cpus` | | `0` | Override `GOMAXPROCS` |
| `--json` | | `false` | Output JSON (also disables live ticker) |
| `--out` | `-o` | `""` | Save output to a file |
| `--thresholds` | | `""` | SLA pass/fail rules (exits `1` on failure) |
| `--version` | `-v` | `false` | Print version and exit |
| `--help` | `-h` | `false` | Show help message |

See [internal/cli/FLAGS.md](internal/cli/FLAGS.md) for detailed flag docs and examples.

---

## Development & Tests

Run all unit tests:

```bash
go test -v ./internal/...
```

Run metrics benchmarks:

```bash
go test -bench=. -benchmem ./internal/metrics
```

---

## License

This project is licensed under the [MIT License](LICENSE).
