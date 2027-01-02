package main

import (
	"slices"
	"sync"
	"testing"
	"time"
)

func TestWarnings(t *testing.T) {
	var got []string
	w := warnings{write: func(problem string) { got = append(got, problem) }}
	start := time.Now()
	w.report("", start)
	w.report(warnWrongSecret, start)
	w.report(warnWrongSecret, start.Add(59*time.Second))
	w.report(warnNoIdentity, start.Add(59*time.Second))
	w.report(warnWrongSecret, start.Add(time.Minute))
	if want := []string{warnWrongSecret, warnNoIdentity, warnWrongSecret}; !slices.Equal(got, want) {
		t.Errorf("wrote %q, want %q", got, want)
	}

	// CPA asks the plugin about many requests at once.
	got = nil
	var requests sync.WaitGroup
	for range 100 {
		requests.Go(func() { w.report(warnNoToken, start) })
	}
	requests.Wait()
	if len(got) != 1 {
		t.Errorf("wrote %d lines for 100 requests at once, want 1", len(got))
	}
}
