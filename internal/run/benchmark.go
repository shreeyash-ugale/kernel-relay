package run

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Metric struct {
	Count       uint64 `json:"count,omitempty"`
	Unsupported bool   `json:"unsupported,omitempty"`
}

type BenchmarkRun struct {
	Name          string            `json:"name"`
	Scheduler     string            `json:"scheduler"`
	FreshHintHits uint64            `json:"fresh_hint_hits"`
	Metrics       map[string]Metric `json:"metrics"`
}

type BenchmarkReport struct {
	Runs []BenchmarkRun `json:"runs"`
}

// ParsePerfStat parses perf stat's stable CSV form (-x,). Unsupported events
// remain in the report rather than being silently dropped.
func ParsePerfStat(input io.Reader) (map[string]Metric, error) {
	reader := csv.NewReader(input)
	reader.FieldsPerRecord = -1
	metrics := make(map[string]Metric)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			return metrics, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read perf CSV: %w", err)
		}
		if len(record) < 3 || strings.TrimSpace(record[2]) == "" {
			continue
		}
		name := strings.TrimSpace(record[2])
		value := strings.TrimSpace(record[0])
		if value == "<not supported>" {
			metrics[name] = Metric{Unsupported: true}
			continue
		}
		count, err := strconv.ParseUint(strings.ReplaceAll(value, ",", ""), 10, 64)
		if err != nil {
			continue
		}
		metrics[name] = Metric{Count: count}
	}
}

func (r BenchmarkReport) JSON() ([]byte, error) { return json.MarshalIndent(r, "", "  ") }

func (r BenchmarkReport) CSV() ([]byte, error) {
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	if err := w.Write([]string{"run", "scheduler", "fresh_hint_hits", "metric", "count", "unsupported"}); err != nil {
		return nil, err
	}
	for _, run := range r.Runs {
		for name, metric := range run.Metrics {
			if err := w.Write([]string{run.Name, run.Scheduler, strconv.FormatUint(run.FreshHintHits, 10), name, strconv.FormatUint(metric.Count, 10), strconv.FormatBool(metric.Unsupported)}); err != nil {
				return nil, err
			}
		}
	}
	w.Flush()
	return out.Bytes(), w.Error()
}
