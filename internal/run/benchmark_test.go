package run

import (
	"strings"
	"testing"
)

func TestParsePerfStatCapturesAvailableAndUnsupportedCounters(t *testing.T) {
	raw := "312707,,L1-dcache-load-misses,100,100.00,,\n<not supported>,,LLC-load-misses,0,0.00,,\n41,,cpu-migrations,100,100.00,,\n"
	metrics, err := ParsePerfStat(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if metrics["L1-dcache-load-misses"].Count != 312707 || !metrics["LLC-load-misses"].Unsupported {
		t.Fatalf("unexpected metrics: %#v", metrics)
	}
}

func TestBenchmarkReportWritesJSONAndCSV(t *testing.T) {
	report := BenchmarkReport{Runs: []BenchmarkRun{{Name: "enabled", Scheduler: "kernel_relay", FreshHintHits: 80, Metrics: map[string]Metric{"cpu-migrations": {Count: 41}}}}}
	jsonBody, err := report.JSON()
	if err != nil || !strings.Contains(string(jsonBody), "fresh_hint_hits") {
		t.Fatalf("json = %s, err = %v", jsonBody, err)
	}
	csvBody, err := report.CSV()
	if err != nil || !strings.Contains(string(csvBody), "cpu-migrations") || !strings.Contains(string(csvBody), "enabled") {
		t.Fatalf("csv = %s, err = %v", csvBody, err)
	}
}
