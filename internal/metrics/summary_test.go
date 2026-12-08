package metrics

import (
	"testing"
	"time"

	"gork/internal/config"
)

func TestCalculateSummary(t *testing.T) {
	c := NewCollector()

	// Add 100 requests with increasing latencies: 1ms, 2ms, ... 100ms
	for i := 1; i <= 100; i++ {
		c.Record(Result{
			StatusCode: 200,
			Latency:    time.Duration(i) * time.Millisecond,
			BytesRead:  1000,
		})
	}

	summary := c.CalculateSummary(10 * time.Second)

	if summary.TotalRequests != 100 {
		t.Errorf("expected 100 total requests, got %d", summary.TotalRequests)
	}
	if summary.Successful != 100 {
		t.Errorf("expected 100 successful requests, got %d", summary.Successful)
	}
	if summary.Failed != 0 {
		t.Errorf("expected 0 failed requests, got %d", summary.Failed)
	}
	if summary.RequestsPerSec != 10.0 {
		t.Errorf("expected 10.0 RPS, got %f", summary.RequestsPerSec)
	}
	if summary.BytesRead != 100000 {
		t.Errorf("expected 100000 bytes read, got %d", summary.BytesRead)
	}

	// Exact min/max/avg
	if summary.Latency.Min != 1*time.Millisecond {
		t.Errorf("expected MinLatency 1ms, got %v", summary.Latency.Min)
	}
	if summary.Latency.Max != 100*time.Millisecond {
		t.Errorf("expected MaxLatency 100ms, got %v", summary.Latency.Max)
	}
	if summary.Latency.Avg != 50500*time.Microsecond { // (100 * 101 / 2) * 1000 / 100 = 50500 µs = 50.5ms
		t.Errorf("expected AvgLatency 50.5ms, got %v", summary.Latency.Avg)
	}

	// StdDev should be approximately 28.86 ms for uniform distribution 1..100
	if summary.Latency.StdDev < 28*time.Millisecond || summary.Latency.StdDev > 30*time.Millisecond {
		t.Errorf("expected StdDev ~29ms, got %v", summary.Latency.StdDev)
	}

	// Percentiles (within logarithmic histogram tolerance ~2-3%)
	if summary.Latency.P50 < 45*time.Millisecond || summary.Latency.P50 > 55*time.Millisecond {
		t.Errorf("expected P50 ~50ms, got %v", summary.Latency.P50)
	}
	if summary.Latency.P95 < 90*time.Millisecond || summary.Latency.P95 > 100*time.Millisecond {
		t.Errorf("expected P95 ~95ms, got %v", summary.Latency.P95)
	}
	if summary.Latency.P99 < 95*time.Millisecond || summary.Latency.P99 > 100*time.Millisecond {
		t.Errorf("expected P99 ~99ms, got %v", summary.Latency.P99)
	}

	// Availability & Transfer
	if summary.Availability.SuccessRate != 100.0 {
		t.Errorf("expected 100%% success rate, got %f", summary.Availability.SuccessRate)
	}
	if summary.Availability.Count2xx != 100 {
		t.Errorf("expected 100 2xx responses, got %d", summary.Availability.Count2xx)
	}
	if summary.Transfer.BytesRead != 100000 {
		t.Errorf("expected 100000 download bytes, got %d", summary.Transfer.BytesRead)
	}
}

func TestBottleneckDiagnosis(t *testing.T) {
	t.Run("Server/Backend Bottleneck", func(t *testing.T) {
		c := NewCollector()
		for i := 0; i < 10; i++ {
			c.Record(Result{
				StatusCode:      200,
				Latency:         100 * time.Millisecond,
				TTFBDuration:    90 * time.Millisecond,
				TCPDuration:     2 * time.Millisecond,
				TLSDuration:     3 * time.Millisecond,
				ContentDuration: 5 * time.Millisecond,
				BytesRead:       512,
				ConnReused:      i > 0, // 90% reuse
			})
		}
		s := c.CalculateSummary(1 * time.Second)
		if s.Diagnosis == nil || s.Diagnosis.PrimaryBottleneck != "Server/Backend Bottleneck" {
			t.Fatalf("expected Server/Backend Bottleneck, got %+v", s.Diagnosis)
		}
	})

	t.Run("Network/Handshake Bottleneck", func(t *testing.T) {
		c := NewCollector()
		for i := 0; i < 10; i++ {
			c.Record(Result{
				StatusCode:      200,
				Latency:         100 * time.Millisecond,
				TCPDuration:     40 * time.Millisecond,
				TLSDuration:     40 * time.Millisecond,
				TTFBDuration:    15 * time.Millisecond,
				ContentDuration: 5 * time.Millisecond,
				BytesRead:       512,
				ConnReused:      false, // 0% reuse
			})
		}
		s := c.CalculateSummary(1 * time.Second)
		if s.Diagnosis == nil || s.Diagnosis.PrimaryBottleneck != "Network/Handshake Bottleneck" {
			t.Fatalf("expected Network/Handshake Bottleneck, got %+v", s.Diagnosis)
		}
	})

	t.Run("DNS Bottleneck", func(t *testing.T) {
		c := NewCollector()
		for i := 0; i < 5; i++ {
			c.Record(Result{
				StatusCode:   200,
				Latency:      60 * time.Millisecond,
				DNSDuration:  45 * time.Millisecond,
				TTFBDuration: 10 * time.Millisecond,
				BytesRead:    256,
				ConnReused:   true,
			})
		}
		s := c.CalculateSummary(1 * time.Second)
		if s.Diagnosis == nil || s.Diagnosis.PrimaryBottleneck != "DNS Bottleneck" {
			t.Fatalf("expected DNS Bottleneck, got %+v", s.Diagnosis)
		}
	})

	t.Run("Payload/Bandwidth Bottleneck", func(t *testing.T) {
		c := NewCollector()
		for i := 0; i < 10; i++ {
			c.Record(Result{
				StatusCode:      200,
				Latency:         100 * time.Millisecond,
				TTFBDuration:    20 * time.Millisecond,
				ContentDuration: 80 * time.Millisecond,
				BytesRead:       128 * 1024, // 128 KB
				ConnReused:      true,
			})
		}
		s := c.CalculateSummary(1 * time.Second)
		if s.Diagnosis == nil || s.Diagnosis.PrimaryBottleneck != "Payload/Bandwidth Bottleneck" {
			t.Fatalf("expected Payload/Bandwidth Bottleneck, got %+v", s.Diagnosis)
		}
	})

	t.Run("High Error Rate", func(t *testing.T) {
		c := NewCollector()
		for i := 0; i < 10; i++ {
			code := 200
			if i < 2 {
				code = 500
			}
			c.Record(Result{
				StatusCode:   code,
				Latency:      20 * time.Millisecond,
				TTFBDuration: 15 * time.Millisecond,
				ConnReused:   true,
			})
		}
		s := c.CalculateSummary(1 * time.Second)
		if s.Diagnosis == nil || s.Diagnosis.PrimaryBottleneck != "High Error Rate" {
			t.Fatalf("expected High Error Rate, got %+v", s.Diagnosis)
		}
	})

	t.Run("Balanced / Healthy", func(t *testing.T) {
		c := NewCollector()
		for i := 0; i < 10; i++ {
			c.Record(Result{
				StatusCode:      200,
				Latency:         10 * time.Millisecond,
				TTFBDuration:    5 * time.Millisecond,
				ContentDuration: 3 * time.Millisecond,
				BytesRead:       512,
				ConnReused:      true,
			})
		}
		s := c.CalculateSummary(1 * time.Second)
		if s.Diagnosis == nil || s.Diagnosis.PrimaryBottleneck != "Balanced / Healthy" {
			t.Fatalf("expected Balanced / Healthy, got %+v", s.Diagnosis)
		}
	})
}

func TestEvaluateThresholds(t *testing.T) {
	summary := &Summary{
		RequestsPerSec: 1200.5,
		Latency: LatencySummary{
			Avg:  40 * time.Millisecond,
			Max:  200 * time.Millisecond,
			P50:  30 * time.Millisecond,
			P75:  50 * time.Millisecond,
			P90:  80 * time.Millisecond,
			P95:  100 * time.Millisecond,
			P99:  150 * time.Millisecond,
			P999: 190 * time.Millisecond,
		},
		Availability: AvailabilitySummary{
			ErrorRate:   0.5,
			SuccessRate: 99.5,
		},
	}

	passingRules := []config.ThresholdRule{
		{Raw: "p50<=30ms", Metric: "p50", Operator: "<=", Duration: 30 * time.Millisecond, IsDuration: true},
		{Raw: "p95<150ms", Metric: "p95", Operator: "<", Duration: 150 * time.Millisecond, IsDuration: true},
		{Raw: "p99.9<=200ms", Metric: "p99.9", Operator: "<=", Duration: 200 * time.Millisecond, IsDuration: true},
		{Raw: "avg<50ms", Metric: "avg", Operator: "<", Duration: 50 * time.Millisecond, IsDuration: true},
		{Raw: "error-rate<1.0", Metric: "error-rate", Operator: "<", Value: 1.0},
		{Raw: "success-rate>=99.5", Metric: "success-rate", Operator: ">=", Value: 99.5},
		{Raw: "rps>1000", Metric: "rps", Operator: ">", Value: 1000},
	}

	res := EvaluateThresholds(summary, passingRules)
	if res == nil || !res.Passed {
		t.Fatalf("expected all thresholds to pass, got %+v", res)
	}
	if len(res.Results) != len(passingRules) {
		t.Fatalf("expected %d results, got %d", len(passingRules), len(res.Results))
	}

	failingRules := []config.ThresholdRule{
		{Raw: "p95<150ms", Metric: "p95", Operator: "<", Duration: 150 * time.Millisecond, IsDuration: true},
		{Raw: "rps>2000", Metric: "rps", Operator: ">", Value: 2000},
	}

	failRes := EvaluateThresholds(summary, failingRules)
	if failRes == nil || failRes.Passed {
		t.Fatalf("expected threshold evaluation to fail, got %+v", failRes)
	}
	if !failRes.Results[0].Passed || failRes.Results[1].Passed {
		t.Errorf("unexpected per-rule pass/fail states: %+v", failRes.Results)
	}
}
