package main

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProgressKeepsInstalledVersion(t *testing.T) {
	m := tuiModel{states: []toolState{{Tool: tool{Key: "test-local"}, Installed: "1.2.3"}}, width: 112, height: 28, state: working, workText: "正在检查安装包"}
	if s := m.View(); !strings.Contains(s, "1.2.3") || !strings.Contains(s, m.workText) || !strings.Contains(s, "Harness Terminal") {
		t.Fatal(s)
	}
}

func TestLateScanAndPreviewIgnored(t *testing.T) {
	m := tuiModel{configErr: "fixture", states: []toolState{{Tool: tool{Key: "kept"}}}, chg: map[string]changelogState{}}
	refreshed, _ := m.refresh()
	m = refreshed.(tuiModel)
	for _, msg := range []any{localDoneMsg{gen: 0}, changelogMsg{gen: 0, prefetch: true, key: "old", entries: []changeEntry{{}}}} {
		next, cmd := m.Update(msg)
		m = next.(tuiModel)
		if cmd != nil || len(m.states) != 1 || m.states[0].Tool.Key != "kept" || m.localReady || len(m.chg) != 0 {
			t.Fatal("stale result changed the new scan")
		}
	}
	next, _ := m.Update(localDoneMsg{gen: m.scanGen, states: []toolState{{CheckErr: "unsupported"}}})
	if !next.(tuiModel).localReady || next.(tuiModel).configErr != "fixture" {
		t.Fatal("current result ignored")
	}
}

func TestParallelChecksBoundAndCoverage(t *testing.T) {
	var active, peak atomic.Int32
	seen := make([]atomic.Int32, 32)
	ready := make(chan struct{}, len(seen))
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		parallelChecks(len(seen), func(i int) {
			n := active.Add(1)
			for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
			}
			ready <- struct{}{}
			<-release
			seen[i].Add(1)
			active.Add(-1)
		})
		close(done)
	}()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for range 4 {
		select {
		case <-ready:
		case <-timer.C:
			close(release)
			t.Fatal("workers did not overlap")
		}
	}
	close(release)
	<-done
	if peak.Load() != 4 {
		t.Fatalf("peak %d", peak.Load())
	}
	for i := range seen {
		if seen[i].Load() != 1 {
			t.Fatalf("index %d not checked exactly once", i)
		}
	}
}
