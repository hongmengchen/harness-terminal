package main

import (
	"strings"
	"testing"
)

func TestProgressKeepsInstalledVersion(t *testing.T) {
	m := tuiModel{states: []toolState{{Tool: tool{Key: "test-local"}, Installed: "1.2.3"}}, width: 112, height: 28, state: working, workText: "正在检查安装包"}
	if s := m.View(); !strings.Contains(s, "1.2.3") || !strings.Contains(s, m.workText) || !strings.Contains(s, "Harness Terminal") {
		t.Fatal(s)
	}
}
