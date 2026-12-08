package metrics

import (
	"fmt"
	"math"
	"time"

	"gork/internal/config"
)

// LatencySummary contains statistical distributions of request latencies.
type LatencySummary struct {
	Min    time.Duration `json:"min"`
	Avg    time.Duration `json:"avg"`
	Max    time.Duration `json:"max"`
	StdDev time.Duration `json:"stddev"`
	P50    time.Duration `json:"p50"`
	P75    time.Duration `json:"p75"`
	P90    time.Duration `json:"p90"`
	P95    time.Duration `json:"p95"`
	P99    time.Duration `json:"p99"`
	P999   time.Duration `json:"p99_9"`
}

// PhaseSummary holds min/avg/max timing for an individual network phase.
type PhaseSummary struct {
	Min time.Duration `json:"min"`
	Avg time.Duration `json:"avg"`
	Max time.Duration `json:"max"`
}

// LatencyPhaseSummary encapsulates breakdown of latency across network lifecycle stages.
type LatencyPhaseSummary struct {
	DNS     PhaseSummary `json:"dns"`
	TCP     PhaseSummary `json:"tcp"`
	TLS     PhaseSummary `json:"tls"`
	TTFB    PhaseSummary `json:"ttfb"`
	Content PhaseSummary `json:"content"`
}

// ConnectionSummary represents TCP keep-alive connection reuse metrics.
type ConnectionSummary struct {
	TotalAttempts int64   `json:"total_attempts"`
	Reused        int64   `json:"reused"`
	New           int64   `json:"new"`
	ReusedPct     float64 `json:"reused_pct"`
}

// TransferSummary tracks bidirectional payload transfer throughput.
type TransferSummary struct {
	BytesSent    int64   `json:"bytes_sent"`
	BytesRead    int64   `json:"bytes_read"`
	TotalBytes   int64   `json:"total_bytes"`
	UploadRate   float64 `json:"upload_bytes_per_sec"`
	DownloadRate float64 `json:"download_bytes_per_sec"`
	MinBodyBytes int64   `json:"min_body_bytes"`
	AvgBodyBytes int64   `json:"avg_body_bytes"`
	MaxBodyBytes int64   `json:"max_body_bytes"`
}

// AvailabilitySummary categorizes request success and status code classes.
type AvailabilitySummary struct {
	SuccessRate float64 `json:"success_rate_pct"`
	ErrorRate   float64 `json:"error_rate_pct"`
	Count2xx    int64   `json:"count_2xx"`
	Count3xx    int64   `json:"count_3xx"`
	Count4xx    int64   `json:"count_4xx"`
	Count5xx    int64   `json:"count_5xx"`
}

// StageSummary records performance metrics for a single stage in a multi-stage benchmark.
type StageSummary struct {
	Name        string        `json:"name"`
	Duration    time.Duration `json:"duration"`
	Concurrency string        `json:"concurrency"`
	Requests    int64         `json:"requests"`
	RPS         float64       `json:"rps"`
	AvgLatency  time.Duration `json:"avg_latency"`
	P95Latency  time.Duration `json:"p95_latency"`
	Errors      int64         `json:"errors"`
}

// BreakpointSummary documents the saturation / breaking point discovered in step-load testing.
type BreakpointSummary struct {
	Triggered         bool          `json:"triggered"`
	BreakingConns     int           `json:"breaking_conns,omitempty"`
	BreakingRPS       float64       `json:"breaking_rps,omitempty"`
	BreakingLatency   time.Duration `json:"breaking_latency,omitempty"`
	BreakingErrorRate float64       `json:"breaking_error_rate,omitempty"`
	Reason            string        `json:"reason,omitempty"`
}

// DiagnosisSummary provides automated root-cause analysis of performance bottlenecks.
type DiagnosisSummary struct {
	PrimaryBottleneck string   `json:"primary_bottleneck"`
	Verdict           string   `json:"verdict"`
	Checks            []string `json:"checks"`
}

// ThresholdResult records the evaluation of a single SLA threshold rule.
type ThresholdResult struct {
	Rule     string `json:"rule"`
	Metric   string `json:"metric"`
	Operator string `json:"operator"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Passed   bool   `json:"passed"`
}

// ThresholdSummary aggregates all SLA threshold evaluations.
type ThresholdSummary struct {
	Passed  bool              `json:"passed"`
	Results []ThresholdResult `json:"results"`
}

// Summary represents the comprehensive benchmark report.
type Summary struct {
	TotalRequests  int64         `json:"total_requests"`
	Successful     int64         `json:"successful"`
	Failed         int64         `json:"failed"`
	Duration       time.Duration `json:"duration"`
	RequestsPerSec float64       `json:"requests_per_sec"`
	BytesRead      int64         `json:"bytes_read"`
	BytesPerSec    float64       `json:"bytes_per_sec"`

	// Extended Metrics
	Latency      LatencySummary      `json:"latency"`
	Phases       LatencyPhaseSummary `json:"phases"`
	Connections  ConnectionSummary   `json:"connections"`
	Transfer     TransferSummary     `json:"transfer"`
	Availability AvailabilitySummary `json:"availability"`

	// Stage and Breakpoint Telemetry
	Stages     []StageSummary     `json:"stages,omitempty"`
	Breakpoint *BreakpointSummary `json:"breakpoint,omitempty"`
	Diagnosis  *DiagnosisSummary  `json:"diagnosis,omitempty"`
	Thresholds *ThresholdSummary  `json:"thresholds,omitempty"`

	StatusCodes map[int]int64    `json:"status_codes"`
	Errors      map[string]int64 `json:"errors,omitempty"`
}

func (c *Collector) latencyCount() int64 {
	var count int64
	for i := 0; i < numBuckets; i++ {
		count += c.Buckets[i]
	}
	return count
}

func (c *Collector) percentile(p float64, totalCount int64) time.Duration {
	if totalCount == 0 {
		return 0
	}
	target := int64(math.Ceil(float64(totalCount) * p))
	var count int64
	for i := 0; i < numBuckets; i++ {
		count += c.Buckets[i]
		if count >= target {
			lat := bucketToLatency(i)
			if c.MinLatency > 0 && lat < c.MinLatency {
				return c.MinLatency
			}
			if c.MaxLatency > 0 && lat > c.MaxLatency {
				return c.MaxLatency
			}
			return lat
		}
	}
	return c.MaxLatency
}

// CalculateSummary aggregates collected metrics over the specified test duration.
func (c *Collector) CalculateSummary(duration time.Duration) *Summary {
	s := &Summary{
		TotalRequests: c.TotalRequests,
		Successful:    c.Successful,
		Failed:        c.Failed,
		Duration:      duration,
		BytesRead:     c.BytesRead,
		StatusCodes:   c.StatusCodes,
		Errors:        c.Errors,
	}

	durationSec := duration.Seconds()
	if durationSec > 0 {
		s.RequestsPerSec = float64(s.TotalRequests) / durationSec
		s.BytesPerSec = float64(s.BytesRead) / durationSec
	}

	// 1. Overall Latency Distributions
	latCount := c.latencyCount()
	if latCount > 0 {
		s.Latency.Min = c.MinLatency
		s.Latency.Max = c.MaxLatency
		s.Latency.Avg = time.Duration(c.TotalLatency.Nanoseconds() / latCount)

		if latCount > 1 {
			meanNs := float64(c.TotalLatency.Nanoseconds()) / float64(latCount)
			meanSq := c.SumSqLatency / float64(latCount)
			variance := meanSq - (meanNs * meanNs)
			if variance > 0 {
				s.Latency.StdDev = time.Duration(math.Sqrt(variance))
			}
		}

		s.Latency.P50 = c.percentile(0.50, latCount)
		s.Latency.P75 = c.percentile(0.75, latCount)
		s.Latency.P90 = c.percentile(0.90, latCount)
		s.Latency.P95 = c.percentile(0.95, latCount)
		s.Latency.P99 = c.percentile(0.99, latCount)
		s.Latency.P999 = c.percentile(0.999, latCount)
	}

	// 2. HTTP Timing Phase Breakdown
	s.Phases.DNS = PhaseSummary{Min: c.DNSStats.Min, Avg: c.DNSStats.Avg(), Max: c.DNSStats.Max}
	s.Phases.TCP = PhaseSummary{Min: c.TCPStats.Min, Avg: c.TCPStats.Avg(), Max: c.TCPStats.Max}
	s.Phases.TLS = PhaseSummary{Min: c.TLSStats.Min, Avg: c.TLSStats.Avg(), Max: c.TLSStats.Max}
	s.Phases.TTFB = PhaseSummary{Min: c.TTFBStats.Min, Avg: c.TTFBStats.Avg(), Max: c.TTFBStats.Max}
	s.Phases.Content = PhaseSummary{Min: c.ContentStats.Min, Avg: c.ContentStats.Avg(), Max: c.ContentStats.Max}

	// 3. Connection Reuse Metrics
	totalAttempts := c.ConnsReused + c.ConnsNew
	s.Connections.TotalAttempts = totalAttempts
	s.Connections.Reused = c.ConnsReused
	s.Connections.New = c.ConnsNew
	if totalAttempts > 0 {
		s.Connections.ReusedPct = (float64(c.ConnsReused) / float64(totalAttempts)) * 100.0
	}

	// 4. Bidirectional Data Transfer & Response Body Sizes
	s.Transfer.BytesSent = c.BytesSent
	s.Transfer.BytesRead = c.BytesRead
	s.Transfer.TotalBytes = c.BytesSent + c.BytesRead
	if durationSec > 0 {
		s.Transfer.UploadRate = float64(c.BytesSent) / durationSec
		s.Transfer.DownloadRate = float64(c.BytesRead) / durationSec
	}
	s.Transfer.MinBodyBytes = c.MinBodySize
	s.Transfer.MaxBodyBytes = c.MaxBodySize
	if c.TotalRequests > 0 {
		s.Transfer.AvgBodyBytes = c.BytesRead / c.TotalRequests
	}

	// 5. Availability & Status Code Classes
	if c.TotalRequests > 0 {
		s.Availability.SuccessRate = (float64(c.Successful) / float64(c.TotalRequests)) * 100.0
		s.Availability.ErrorRate = (float64(c.Failed) / float64(c.TotalRequests)) * 100.0
	}
	s.Availability.Count2xx = c.Count2xx
	s.Availability.Count3xx = c.Count3xx
	s.Availability.Count4xx = c.Count4xx
	s.Availability.Count5xx = c.Count5xx

	s.Diagnosis = diagnose(s)

	return s
}

func diagnose(s *Summary) *DiagnosisSummary {
	if s.TotalRequests == 0 {
		return nil
	}

	avgLat := s.Latency.Avg
	var ttfbPct, contentPct float64
	if avgLat > 0 {
		ttfbPct = (float64(s.Phases.TTFB.Avg) / float64(avgLat)) * 100.0
		contentPct = (float64(s.Phases.Content.Avg) / float64(avgLat)) * 100.0
	}

	hasConnStats := s.Connections.TotalAttempts > 0
	lowReuse := hasConnStats && s.Connections.ReusedPct < 80.0
	highReuse := !hasConnStats || s.Connections.ReusedPct >= 80.0

	const (
		dnsElevatedThreshold     = 20 * time.Millisecond
		tcpElevatedThreshold     = 20 * time.Millisecond
		tlsElevatedThreshold     = 30 * time.Millisecond
		largeBodyThresholdBytes  = 32 * 1024
	)

	elevatedDNS := s.Phases.DNS.Avg > dnsElevatedThreshold
	elevatedHandshake := s.Phases.TCP.Avg > tcpElevatedThreshold || s.Phases.TLS.Avg > tlsElevatedThreshold
	healthyHandshake := !elevatedHandshake
	largeBody := s.Transfer.AvgBodyBytes >= largeBodyThresholdBytes

	var checks []string

	// Availability check
	if s.Availability.ErrorRate > 1.0 {
		checks = append(checks, fmt.Sprintf("High error rate: %.2f%% (%d failed: 4xx=%d, 5xx=%d)",
			s.Availability.ErrorRate, s.Failed, s.Availability.Count4xx, s.Availability.Count5xx))
	} else if s.Failed > 0 {
		checks = append(checks, fmt.Sprintf("Low error rate: %.2f%% (%d failed)", s.Availability.ErrorRate, s.Failed))
	} else {
		checks = append(checks, "Availability healthy: 0.00% error rate")
	}

	// DNS check
	if elevatedDNS {
		checks = append(checks, fmt.Sprintf("Elevated DNS lookup average: %s", s.Phases.DNS.Avg.Round(time.Microsecond)))
	} else if s.Phases.DNS.Avg > 0 {
		checks = append(checks, fmt.Sprintf("DNS lookup healthy: avg %s", s.Phases.DNS.Avg.Round(time.Microsecond)))
	}

	// Keep-Alive & TCP/TLS handshake check
	if lowReuse && elevatedHandshake {
		checks = append(checks, fmt.Sprintf("Low Keep-Alive reuse (%.1f%%) with elevated TCP/TLS setup (TCP=%s, TLS=%s)",
			s.Connections.ReusedPct, s.Phases.TCP.Avg.Round(time.Microsecond), s.Phases.TLS.Avg.Round(time.Microsecond)))
	} else if lowReuse {
		checks = append(checks, fmt.Sprintf("Low Keep-Alive reuse: %.1f%% (consider connection pooling)", s.Connections.ReusedPct))
	} else if hasConnStats {
		checks = append(checks, fmt.Sprintf("Keep-Alive reuse healthy: %.1f%%", s.Connections.ReusedPct))
	}

	// TTFB / Server processing check
	if ttfbPct > 70.0 {
		checks = append(checks, fmt.Sprintf("Server processing (TTFB) accounts for %.1f%% of avg latency (%s / %s)",
			ttfbPct, s.Phases.TTFB.Avg.Round(time.Microsecond), avgLat.Round(time.Microsecond)))
	} else if s.Phases.TTFB.Avg > 0 {
		checks = append(checks, fmt.Sprintf("Server processing (TTFB) accounts for %.1f%% of avg latency", ttfbPct))
	}

	// Payload / Content download check
	if contentPct > 40.0 && largeBody {
		checks = append(checks, fmt.Sprintf("Content download accounts for %.1f%% of avg latency with %d B avg body",
			contentPct, s.Transfer.AvgBodyBytes))
	} else if contentPct > 40.0 {
		checks = append(checks, fmt.Sprintf("Content download accounts for %.1f%% of avg latency", contentPct))
	}

	var primary, verdict string
	switch {
	case s.Availability.ErrorRate >= 5.0:
		primary = "High Error Rate"
		verdict = "Elevated 4xx/5xx or transport errors are degrading reliability; inspect server logs and error breakdown."
	case lowReuse && elevatedHandshake:
		primary = "Network/Handshake Bottleneck"
		verdict = "Low Keep-Alive reuse combined with elevated TCP/TLS setup times; enable or tune connection pooling."
	case elevatedDNS:
		primary = "DNS Bottleneck"
		verdict = "Elevated DNS lookup latency is adding overhead; consider DNS caching or local resolver tuning."
	case contentPct > 40.0 && largeBody:
		primary = "Payload/Bandwidth Bottleneck"
		verdict = "Content download dominates latency with large response bodies; consider compression, pagination, or smaller payloads."
	case ttfbPct > 70.0 && healthyHandshake && highReuse:
		primary = "Server/Backend Bottleneck"
		verdict = "TTFB dominates latency while TCP/TLS and Keep-Alive reuse are healthy; optimize backend processing or database queries."
	case s.Availability.ErrorRate > 1.0:
		primary = "High Error Rate"
		verdict = "Error rate exceeds 1%; investigate failing responses or transport errors."
	default:
		primary = "Balanced / Healthy"
		verdict = "No single dominant bottleneck detected across DNS, handshake, backend, or payload phases."
	}

	return &DiagnosisSummary{
		PrimaryBottleneck: primary,
		Verdict:           verdict,
		Checks:            checks,
	}
}

// EvaluateThresholds evaluates parsed SLA threshold rules against a completed benchmark Summary.
func EvaluateThresholds(s *Summary, rules []config.ThresholdRule) *ThresholdSummary {
	if s == nil || len(rules) == 0 {
		return nil
	}

	out := &ThresholdSummary{
		Passed:  true,
		Results: make([]ThresholdResult, 0, len(rules)),
	}

	for _, rule := range rules {
		res := ThresholdResult{
			Rule:     rule.Raw,
			Metric:   rule.Metric,
			Operator: rule.Operator,
		}

		if rule.IsDuration {
			var actual time.Duration
			switch rule.Metric {
			case "p50":
				actual = s.Latency.P50
			case "p75":
				actual = s.Latency.P75
			case "p90":
				actual = s.Latency.P90
			case "p95":
				actual = s.Latency.P95
			case "p99":
				actual = s.Latency.P99
			case "p99.9":
				actual = s.Latency.P999
			case "avg":
				actual = s.Latency.Avg
			case "max":
				actual = s.Latency.Max
			}
			res.Expected = rule.Duration.String()
			res.Actual = actual.Round(time.Microsecond).String()
			res.Passed = compareFloat(float64(actual), rule.Operator, float64(rule.Duration))
		} else {
			var actual float64
			switch rule.Metric {
			case "error-rate":
				actual = s.Availability.ErrorRate
				res.Expected = fmt.Sprintf("%.2f%%", rule.Value)
				res.Actual = fmt.Sprintf("%.2f%%", actual)
			case "success-rate":
				actual = s.Availability.SuccessRate
				res.Expected = fmt.Sprintf("%.2f%%", rule.Value)
				res.Actual = fmt.Sprintf("%.2f%%", actual)
			case "rps":
				actual = s.RequestsPerSec
				res.Expected = fmt.Sprintf("%.2f", rule.Value)
				res.Actual = fmt.Sprintf("%.2f", actual)
			}
			res.Passed = compareFloat(actual, rule.Operator, rule.Value)
		}

		if !res.Passed {
			out.Passed = false
		}
		out.Results = append(out.Results, res)
	}

	return out
}

func compareFloat(actual float64, op string, target float64) bool {
	switch op {
	case "<":
		return actual < target
	case "<=":
		return actual <= target
	case ">":
		return actual > target
	case ">=":
		return actual >= target
	default:
		return false
	}
}
