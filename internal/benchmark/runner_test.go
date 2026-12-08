package benchmark

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gork/internal/config"
)

func TestBenchmarkRunAgainstMockServer(t *testing.T) {
	var requestCount int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requestCount, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status":"ok"}`)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Threads:     2,
		Connections: 10,
		Duration:    500 * time.Millisecond,
		Timeout:     2 * time.Second,
		Method:      "GET",
	}

	summary := Run(cfg)

	if summary.TotalRequests == 0 {
		t.Fatal("expected > 0 total requests")
	}
	if summary.Successful == 0 {
		t.Fatal("expected > 0 successful requests")
	}
	if summary.Failed != 0 {
		t.Errorf("expected 0 failed requests, got %d", summary.Failed)
	}
	if summary.StatusCodes[200] != summary.TotalRequests {
		t.Errorf("expected all requests to be 200 OK, got %d vs %d", summary.StatusCodes[200], summary.TotalRequests)
	}
	if summary.RequestsPerSec <= 0 {
		t.Errorf("expected positive requests per second, got %f", summary.RequestsPerSec)
	}
	if summary.Latency.Min <= 0 {
		t.Errorf("expected positive min latency, got %v", summary.Latency.Min)
	}
	if summary.BytesRead <= 0 {
		t.Errorf("expected positive bytes read, got %d", summary.BytesRead)
	}
}

func TestBenchmarkRunWithContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Threads:     1,
		Connections: 2,
		Duration:    10 * time.Second, // Long duration
		Timeout:     2 * time.Second,
		Method:      "GET",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	summary := RunWithContext(ctx, cfg)
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Errorf("expected fast cancellation, took %v", elapsed)
	}
	if summary == nil {
		t.Fatal("expected non-nil summary on cancellation")
	}
}

func TestBenchmarkRampingStages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "pong")
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:     server.URL,
		Threads: 2,
		Stages: []config.StageConfig{
			{Name: "Ramp", Duration: 200 * time.Millisecond, StartConns: 1, TargetConns: 5},
			{Name: "Hold", Duration: 200 * time.Millisecond, StartConns: 5, TargetConns: 5},
		},
		Timeout: 1 * time.Second,
		Method:  "GET",
	}

	summary := Run(cfg)
	if summary.TotalRequests == 0 {
		t.Fatal("expected requests in staged run")
	}
	if len(summary.Stages) != 2 {
		t.Fatalf("expected 2 stage summaries, got %d", len(summary.Stages))
	}
	if summary.Stages[0].Name != "Ramp" || summary.Stages[1].Name != "Hold" {
		t.Errorf("unexpected stage names: %s, %s", summary.Stages[0].Name, summary.Stages[1].Name)
	}
}

func TestBenchmarkStepLoadBreakpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(20 * time.Millisecond) // Artificial latency
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:          server.URL,
		Threads:      1,
		StepLoad:     true,
		StepConns:    2,
		StepDuration: 100 * time.Millisecond,
		MaxLatency:   10 * time.Millisecond, // Lower than the 20ms mock server sleep
		MaxConns:     10,
		Timeout:      1 * time.Second,
		Method:       "GET",
	}

	summary := Run(cfg)
	if summary.Breakpoint == nil {
		t.Fatal("expected breakpoint triggered")
	}
	if !summary.Breakpoint.Triggered {
		t.Errorf("expected Breakpoint.Triggered true")
	}
	if summary.Breakpoint.BreakingConns != 2 {
		t.Errorf("expected breaking conns 2, got %d", summary.Breakpoint.BreakingConns)
	}
}

func TestFormatProgressLine(t *testing.T) {
	p := &Progress{}
	p.ActiveConns.Store(50)
	p.Requests.Store(14200)
	p.Errors.Store(0)

	line := formatProgressLine(p, 12500*time.Millisecond, 30*time.Second)
	expected := "[12.5s/30s] Conns: 50 | Req: 14,200 | RPS: 1,136.0 | Errors: 0"
	if line != expected {
		t.Errorf("expected %q, got %q", expected, line)
	}
}

func TestStartProgressTickerClearsLine(t *testing.T) {
	p := &Progress{}
	p.ActiveConns.Store(5)
	p.Requests.Store(100)

	var buf bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stop := startProgressTicker(ctx, p, 5*time.Second, &buf)
	time.Sleep(600 * time.Millisecond)
	stop()

	out := buf.String()
	if !strings.Contains(out, "Conns: 5") {
		t.Errorf("expected progress line in output, got %q", out)
	}
	if !strings.HasSuffix(out, "\r\033[K") {
		t.Errorf("expected cleared line suffix, got %q", out)
	}
}
