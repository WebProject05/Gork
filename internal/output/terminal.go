package output

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"gork/internal/config"
	"gork/internal/metrics"
)

type styler struct {
	enabled bool
}

func newStyler(cfg *config.Config) styler {
	if cfg != nil && cfg.OutFile != "" {
		return styler{enabled: false}
	}
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return styler{enabled: false}
	}
	fi, err := os.Stdout.Stat()
	if err != nil || (fi.Mode()&os.ModeCharDevice) == 0 {
		return styler{enabled: false}
	}
	return styler{enabled: true}
}

func (st styler) wrap(code, text string) string {
	if !st.enabled {
		return text
	}
	return code + text + "\033[0m"
}

func (st styler) bold(text string) string   { return st.wrap("\033[1m", text) }
func (st styler) dim(text string) string    { return st.wrap("\033[2m", text) }
func (st styler) cyan(text string) string   { return st.wrap("\033[1;36m", text) }
func (st styler) green(text string) string  { return st.wrap("\033[1;32m", text) }
func (st styler) yellow(text string) string { return st.wrap("\033[1;33m", text) }
func (st styler) red(text string) string    { return st.wrap("\033[1;31m", text) }

// PrintTerminal formats the benchmark summary into a clean, human-readable terminal report.
func PrintTerminal(cfg *config.Config, s *metrics.Summary) string {
	var b strings.Builder
	st := newStyler(cfg)

	b.WriteString(fmt.Sprintf("\n%s %s\n", st.bold("Running"), fmt.Sprintf("%s test @ %s", cfg.Duration, cfg.URL)))
	b.WriteString(st.dim(fmt.Sprintf("  %d thread(s) and %d connection(s)", cfg.Threads, cfg.Connections)))
	if cfg.Rate > 0 {
		b.WriteString(st.dim(fmt.Sprintf(" | target rate: %d req/sec", cfg.Rate)))
	}
	if cfg.Warmup > 0 {
		b.WriteString(st.dim(fmt.Sprintf(" | warmup: %s", cfg.Warmup)))
	}
	b.WriteString("\n\n")

	// Quick Highlights Bar
	errLabel := st.green(fmt.Sprintf("%.2f%% (%d)", s.Availability.ErrorRate, s.Failed))
	if s.Failed > 0 {
		errLabel = st.red(fmt.Sprintf("%.2f%% (%d)", s.Availability.ErrorRate, s.Failed))
	}
	b.WriteString(fmt.Sprintf("%s  RPS: %s  |  Avg: %s  |  P95: %s  |  Errors: %s\n\n",
		st.cyan("Summary:"),
		st.bold(fmt.Sprintf("%.2f", s.RequestsPerSec)),
		formatDuration(s.Latency.Avg),
		formatDuration(s.Latency.P95),
		errLabel,
	))

	// 1. Breakpoint Saturation Banner (if triggered or run)
	if s.Breakpoint != nil {
		b.WriteString("================================================================================\n")
		if s.Breakpoint.Triggered {
			b.WriteString("🚨 BREAKPOINT SATURATION DETECTED\n")
			b.WriteString(fmt.Sprintf("  Breaking Concurrency: %d connections\n", s.Breakpoint.BreakingConns))
			b.WriteString(fmt.Sprintf("  Throughput at Peak:   %.2f req/sec\n", s.Breakpoint.BreakingRPS))
			b.WriteString(fmt.Sprintf("  P95 Latency at Peak:  %s\n", formatDuration(s.Breakpoint.BreakingLatency)))
			b.WriteString(fmt.Sprintf("  Error Rate at Peak:   %.2f%%\n", s.Breakpoint.BreakingErrorRate))
			b.WriteString(fmt.Sprintf("  Trigger Reason:       %s\n", s.Breakpoint.Reason))
		} else {
			b.WriteString("✅ STEP-LOAD COMPLETED WITHOUT SATURATION (Max ceiling reached)\n")
		}
		b.WriteString("================================================================================\n\n")
	}

	// 2. Stage Progression Table (if multi-stage test)
	if len(s.Stages) > 0 {
		b.WriteString(st.cyan("Stage Progression:") + "\n")
		b.WriteString(fmt.Sprintf("  %-28s %-10s %-12s %-10s %-12s %-12s %-12s %s\n",
			"Stage", "Duration", "Concurrency", "Requests", "RPS", "Avg Latency", "P95 Latency", "Errors"))
		b.WriteString(st.dim(fmt.Sprintf("  %s", strings.Repeat("-", 106))) + "\n")
		for _, stage := range s.Stages {
			b.WriteString(fmt.Sprintf("  %-28s %-10s %-12s %-10d %-12.2f %-12s %-12s %d\n",
				stage.Name, stage.Duration.Round(time.Millisecond), stage.Concurrency, stage.Requests, stage.RPS,
				formatDuration(stage.AvgLatency), formatDuration(stage.P95Latency), stage.Errors))
		}
		b.WriteString("\n")
	}

	// 3. Latency Statistics & Percentiles (compact 2-column layout)
	b.WriteString(st.cyan("Latency:") + "\n")
	b.WriteString(fmt.Sprintf("  %-10s %-14s  %-11s %s\n", "Min:", formatDuration(s.Latency.Min), "50% (P50):", formatDuration(s.Latency.P50)))
	b.WriteString(fmt.Sprintf("  %-10s %-14s  %-11s %s\n", "Avg:", formatDuration(s.Latency.Avg), "75% (P75):", formatDuration(s.Latency.P75)))
	b.WriteString(fmt.Sprintf("  %-10s %-14s  %-11s %s\n", "Max:", formatDuration(s.Latency.Max), "90% (P90):", formatDuration(s.Latency.P90)))
	b.WriteString(fmt.Sprintf("  %-10s %-14s  %-11s %s\n", "StdDev:", formatDuration(s.Latency.StdDev), "95% (P95):", formatDuration(s.Latency.P95)))
	b.WriteString(fmt.Sprintf("  %-10s %-14s  %-11s %s\n", "", "", "99% (P99):", formatDuration(s.Latency.P99)))
	b.WriteString(fmt.Sprintf("  %-10s %-14s  %-11s %s\n\n", "", "", "99.9%:", formatDuration(s.Latency.P999)))

	// 5. HTTP Timing Lifecycle Phase Breakdown
	if s.Phases.TTFB.Avg > 0 || s.Phases.DNS.Avg > 0 || s.Phases.TCP.Avg > 0 {
		b.WriteString(st.cyan("HTTP Lifecycle Phase Breakdown:") + "\n")
		b.WriteString(fmt.Sprintf("  %-26s %-14s %-14s %s\n", "Phase", "Avg", "Min", "Max"))
		b.WriteString(st.dim(fmt.Sprintf("  %s", strings.Repeat("-", 64))) + "\n")
		if s.Phases.DNS.Avg > 0 {
			b.WriteString(fmt.Sprintf("  %-26s %-14s %-14s %s\n", "DNS Lookup:",
				formatDuration(s.Phases.DNS.Avg), formatDuration(s.Phases.DNS.Min), formatDuration(s.Phases.DNS.Max)))
		}
		if s.Phases.TCP.Avg > 0 {
			b.WriteString(fmt.Sprintf("  %-26s %-14s %-14s %s\n", "TCP Connect:",
				formatDuration(s.Phases.TCP.Avg), formatDuration(s.Phases.TCP.Min), formatDuration(s.Phases.TCP.Max)))
		}
		if s.Phases.TLS.Avg > 0 {
			b.WriteString(fmt.Sprintf("  %-26s %-14s %-14s %s\n", "TLS Handshake:",
				formatDuration(s.Phases.TLS.Avg), formatDuration(s.Phases.TLS.Min), formatDuration(s.Phases.TLS.Max)))
		}
		if s.Phases.TTFB.Avg > 0 {
			b.WriteString(fmt.Sprintf("  %-26s %-14s %-14s %s\n", "Server Processing (TTFB):",
				formatDuration(s.Phases.TTFB.Avg), formatDuration(s.Phases.TTFB.Min), formatDuration(s.Phases.TTFB.Max)))
		}
		if s.Phases.Content.Avg > 0 {
			b.WriteString(fmt.Sprintf("  %-26s %-14s %-14s %s\n", "Content Download:",
				formatDuration(s.Phases.Content.Avg), formatDuration(s.Phases.Content.Min), formatDuration(s.Phases.Content.Max)))
		}
		b.WriteString("\n")
	}

	// 6. Connection & Transport Health
	if s.Connections.TotalAttempts > 0 {
		b.WriteString(st.cyan("Connection & Keep-Alive Health:") + "\n")
		b.WriteString(fmt.Sprintf("  Reuse Rate:     %.2f%%\n", s.Connections.ReusedPct))
		b.WriteString(fmt.Sprintf("  Reused Sockets: %d\n", s.Connections.Reused))
		b.WriteString(fmt.Sprintf("  New Sockets:    %d\n", s.Connections.New))
		b.WriteString(fmt.Sprintf("  Total Attempts: %d\n\n", s.Connections.TotalAttempts))
	}

	// 7. Bidirectional Throughput
	b.WriteString(st.cyan("Data Transfer & Throughput:") + "\n")
	b.WriteString(fmt.Sprintf("  Requests/sec:   %.2f\n", s.RequestsPerSec))
	b.WriteString(fmt.Sprintf("  Download Rate:  %s/s (Total: %s)\n",
		formatBytes(int64(s.Transfer.DownloadRate)), formatBytes(s.Transfer.BytesRead)))
	if s.Transfer.BytesSent > 0 {
		b.WriteString(fmt.Sprintf("  Upload Rate:    %s/s (Total: %s)\n",
			formatBytes(int64(s.Transfer.UploadRate)), formatBytes(s.Transfer.BytesSent)))
		b.WriteString(fmt.Sprintf("  Total Traffic:  %s\n", formatBytes(s.Transfer.TotalBytes)))
	}
	if s.Transfer.MaxBodyBytes > 0 {
		b.WriteString(fmt.Sprintf("  Payload Size:   Min: %s | Avg: %s | Max: %s\n",
			formatBytes(s.Transfer.MinBodyBytes), formatBytes(s.Transfer.AvgBodyBytes), formatBytes(s.Transfer.MaxBodyBytes)))
	}
	b.WriteString("\n")

	// 8. Requests & Availability
	b.WriteString(st.cyan("Requests & Availability:") + "\n")
	b.WriteString(fmt.Sprintf("  Total:          %d\n", s.TotalRequests))
	b.WriteString(fmt.Sprintf("  Success Rate:  %.2f%% (%d successful)\n", s.Availability.SuccessRate, s.Successful))
	b.WriteString(fmt.Sprintf("  Error Rate:     %.2f%% (%d failed)\n", s.Availability.ErrorRate, s.Failed))
	b.WriteString(fmt.Sprintf("  Status Classes: 2xx: %d | 3xx: %d | 4xx: %d | 5xx: %d\n\n",
		s.Availability.Count2xx, s.Availability.Count3xx, s.Availability.Count4xx, s.Availability.Count5xx))

	// 9. Status Codes
	if len(s.StatusCodes) > 0 {
		b.WriteString(st.cyan("Status Codes:") + "\n")
		var codes []int
		for code := range s.StatusCodes {
			codes = append(codes, code)
		}
		sort.Ints(codes)

		for _, code := range codes {
			statusText := http.StatusText(code)
			if statusText != "" {
				b.WriteString(fmt.Sprintf("  [%d %s]: %d\n", code, statusText, s.StatusCodes[code]))
			} else {
				b.WriteString(fmt.Sprintf("  [%d]: %d\n", code, s.StatusCodes[code]))
			}
		}
		b.WriteString("\n")
	}

	// 10. Errors
	if len(s.Errors) > 0 {
		b.WriteString(st.red("Error Breakdown:") + "\n")
		var errTypes []string
		for errType := range s.Errors {
			errTypes = append(errTypes, errType)
		}
		sort.Strings(errTypes)

		for _, errType := range errTypes {
			b.WriteString(fmt.Sprintf("  %s: %d\n", errType, s.Errors[errType]))
		}
		b.WriteString("\n")
	}

	// 11. Automated Bottleneck Diagnosis
	if s.Diagnosis != nil {
		b.WriteString(st.cyan("Bottleneck Diagnosis:") + "\n")
		primaryStyled := st.yellow(s.Diagnosis.PrimaryBottleneck)
		switch s.Diagnosis.PrimaryBottleneck {
		case "Balanced / Healthy":
			primaryStyled = st.green(s.Diagnosis.PrimaryBottleneck)
		case "High Error Rate":
			primaryStyled = st.red(s.Diagnosis.PrimaryBottleneck)
		}
		b.WriteString(fmt.Sprintf("  Primary: %s\n", primaryStyled))
		b.WriteString(fmt.Sprintf("  Verdict: %s\n", s.Diagnosis.Verdict))
		for _, chk := range s.Diagnosis.Checks {
			b.WriteString(fmt.Sprintf("  - %s\n", chk))
		}
		b.WriteString("\n")
	}

	// 12. SLA Threshold Gating Results
	if s.Thresholds != nil {
		b.WriteString(st.cyan("SLA Thresholds:") + "\n")
		for _, res := range s.Thresholds.Results {
			badge := st.green("[PASS]")
			if !res.Passed {
				badge = st.red("[FAIL]")
			}
			b.WriteString(fmt.Sprintf("  %s %-14s actual=%-12s expected %s %s\n",
				badge, res.Metric, res.Actual, res.Operator, res.Expected))
		}
		if s.Thresholds.Passed {
			b.WriteString("  " + st.green("Result: ALL THRESHOLDS PASSED") + "\n\n")
		} else {
			b.WriteString("  " + st.red("Result: SLA THRESHOLD(S) FAILED") + "\n\n")
		}
	}

	return b.String()
}

func formatDuration(d time.Duration) string {
	if d == 0 {
		return "0s"
	}
	if d < time.Millisecond {
		return fmt.Sprintf("%.2fµs", float64(d.Nanoseconds())/1000.0)
	}
	if d < time.Second {
		return fmt.Sprintf("%.2fms", float64(d.Nanoseconds())/1000000.0)
	}
	return fmt.Sprintf("%.3fs", d.Seconds())
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
