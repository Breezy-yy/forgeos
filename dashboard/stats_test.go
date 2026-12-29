package main

import (
	"io"
	"testing"
	"time"
)

func TestParseGpuTopStream(t *testing.T) {
	pr, pw := io.Pipe()
	done := make(chan float64, 4)
	go func() {
		parseGpuTopStream(pr, func(pct float64) { done <- pct })
	}()

	// intel_gpu_top -J emits a pretty-printed JSON array of sample objects,
	// one per sample, spread across many lines.
	_, _ = pw.Write([]byte(`[
  {
    "period": { "duration": 1000.0, "unit": "ms" },
    "engines": {
      "Render/3D/0": { "busy": 34.5, "sema": 0.0 },
      "Video/0":     { "busy": 2.0 }
    }
  },
  {
    "engines": {
      "Render/3D/0": { "busy": 78.0 }
    }
  }
]
`))
	pw.Close()

	var first, second float64
	select {
	case first = <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first sample")
	}
	select {
	case second = <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for second sample")
	}

	if first != 34.5 {
		t.Fatalf("first=%v want 34.5", first)
	}
	if second != 78 {
		t.Fatalf("second=%v want 78", second)
	}
}
