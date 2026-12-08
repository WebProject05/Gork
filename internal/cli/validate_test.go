package cli

import (
	"testing"
	"time"

	"gork/internal/config"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *config.Config
		wantErr bool
	}{
		{
			name: "valid config",
			cfg: &config.Config{
				URL:         "http://localhost:8080/test",
				Threads:     4,
				Connections: 50,
				Duration:    10 * time.Second,
				Timeout:     5 * time.Second,
			},
			wantErr: false,
		},
		{
			name: "valid https config",
			cfg: &config.Config{
				URL:         "https://example.com/api",
				Threads:     1,
				Connections: 1,
				Duration:    1 * time.Second,
				Timeout:     1 * time.Second,
			},
			wantErr: false,
		},
		{
			name: "missing URL",
			cfg: &config.Config{
				URL:         "",
				Threads:     1,
				Connections: 1,
				Duration:    1 * time.Second,
				Timeout:     1 * time.Second,
			},
			wantErr: true,
		},
		{
			name: "invalid URL scheme",
			cfg: &config.Config{
				URL:         "ftp://example.com",
				Threads:     1,
				Connections: 1,
				Duration:    1 * time.Second,
				Timeout:     1 * time.Second,
			},
			wantErr: true,
		},
		{
			name: "zero threads",
			cfg: &config.Config{
				URL:         "http://example.com",
				Threads:     0,
				Connections: 10,
				Duration:    5 * time.Second,
				Timeout:     1 * time.Second,
			},
			wantErr: true,
		},
		{
			name: "threads exceeding ceiling",
			cfg: &config.Config{
				URL:         "http://example.com",
				Threads:     20000,
				Connections: 10,
				Duration:    5 * time.Second,
				Timeout:     1 * time.Second,
			},
			wantErr: true,
		},
		{
			name: "zero connections",
			cfg: &config.Config{
				URL:         "http://example.com",
				Threads:     2,
				Connections: 0,
				Duration:    5 * time.Second,
				Timeout:     1 * time.Second,
			},
			wantErr: true,
		},
		{
			name: "negative duration",
			cfg: &config.Config{
				URL:         "http://example.com",
				Threads:     2,
				Connections: 10,
				Duration:    -1 * time.Second,
				Timeout:     1 * time.Second,
			},
			wantErr: true,
		},
		{
			name: "negative warmup",
			cfg: &config.Config{
				URL:         "http://example.com",
				Threads:     2,
				Connections: 10,
				Duration:    5 * time.Second,
				Warmup:      -1 * time.Second,
				Timeout:     1 * time.Second,
			},
			wantErr: true,
		},
		{
			name: "negative rate",
			cfg: &config.Config{
				URL:         "http://example.com",
				Threads:     2,
				Connections: 10,
				Duration:    5 * time.Second,
				Rate:        -10,
				Timeout:     1 * time.Second,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestParseThresholds(t *testing.T) {
	t.Run("valid thresholds", func(t *testing.T) {
		rules, err := ParseThresholds("p95<150ms, p99.9<=300ms, avg<50ms, max<=1s, error-rate<1.0, success-rate>=99.5%, rps>1000")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(rules) != 7 {
			t.Fatalf("expected 7 rules, got %d", len(rules))
		}
		if rules[0].Metric != "p95" || rules[0].Operator != "<" || rules[0].Duration != 150*time.Millisecond {
			t.Errorf("unexpected first rule: %+v", rules[0])
		}
		if rules[5].Metric != "success-rate" || rules[5].Operator != ">=" || rules[5].Value != 99.5 {
			t.Errorf("unexpected success-rate rule: %+v", rules[5])
		}
	})

	invalidCases := []struct {
		name string
		raw  string
	}{
		{"empty rules", " , "},
		{"missing operator", "p95=150ms"},
		{"unsupported metric", "latency<100ms"},
		{"invalid duration", "p95<150"},
		{"negative duration", "p95<-10ms"},
		{"error-rate over 100", "error-rate<150"},
		{"invalid rps", "rps>fast"},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseThresholds(tc.raw); err == nil {
				t.Errorf("expected error for %q, got nil", tc.raw)
			}
		})
	}
}
