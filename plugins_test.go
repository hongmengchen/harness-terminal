package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestNativeManifest(t *testing.T) {
	isolateConfig(t)
	entries, err := manifests.ReadDir("plugins")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := manifests.ReadFile("plugins/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		_, id, _ := strings.Cut(strings.TrimSuffix(e.Name(), ".json"), "-")
		tl, ok := toolByKey(id)
		if !ok || !tl.Checksums || !tl.TUI || tl.PluginSince == "" {
			t.Fatal(id)
		}
		if _, err := decodeManifest(data, id, tl.PluginSince); err != nil {
			t.Fatal(err)
		}
		for _, bad := range [][]byte{
			bytes.ReplaceAll(data, []byte(id), []byte("other")),
			bytes.ReplaceAll(data, []byte("hongmengchen/"), []byte("other/")),
			bytes.ReplaceAll(data, []byte(tl.PluginSince), []byte("999.0.0")),
			bytes.ReplaceAll(data, []byte("harnessTerminal"), []byte("unknownEngine")),
			bytes.ReplaceAll(data, []byte("foreground"), []byte("background")),
		} {
			if _, err := decodeManifest(bad, id, tl.PluginSince); err == nil {
				t.Fatal("invalid manifest", id)
			}
		}
	}
}

func TestPluginPolicy(t *testing.T) {
	isolateConfig(t)
	tl, _ := toolByKey("npm-token")
	t.Setenv("PATH", t.TempDir())
	if _, err := changePolicy(tl, "lock", ""); err == nil {
		t.Fatal("locked missing tool")
	}
	p, err := changePolicy(tl, "lock", "0.7.2")
	if err != nil {
		t.Fatal(err)
	}
	st := toolState{Tool: tl, Plugin: p, Installed: "0.7.2", Path: "old", Latest: "0.8.0"}
	if st.Behind() || allowPlugin(tl, true) == nil {
		t.Fatal("lock ignored")
	}
	if _, _, err := fetchTool(st, nil); err == nil || !strings.Contains(err.Error(), "锁定") {
		t.Fatal(err)
	}
	if _, err := changePolicy(tl, "disable", ""); err != nil {
		t.Fatal(err)
	}
	if allowPlugin(tl, false) == nil || runRun([]string{tl.Key, "version"}) == 0 {
		t.Fatal("disabled launch")
	}
	if !inspect(tl).Plugin.Disabled {
		t.Fatal("disabled plugin was checked")
	}
	if _, err := startPane(tl, "missing", 80, 30); err == nil || !strings.Contains(err.Error(), "停用") {
		t.Fatal(err)
	}
	p, err = changePolicy(tl, "enable", "")
	if err != nil || p.Locked != "0.7.2" {
		t.Fatal(p, err)
	}
	if _, err := changePolicy(tl, "unlock", ""); err != nil || allowPlugin(tl, true) != nil {
		t.Fatal(err)
	}
	if _, err := changePolicy(tool{Key: "untrusted"}, "enable", ""); err == nil {
		t.Fatal("custom tool promoted")
	}
	file, _ := policyFile(tl)
	if err := os.WriteFile(file, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if allowPlugin(tl, false) == nil || allowPlugin(tl, true) == nil {
		t.Fatal("corrupt policy ignored")
	}
}

func TestPluginKeysAndReturn(t *testing.T) {
	isolateConfig(t)
	tl, _ := toolByKey("kube-token")
	m := newTUIModel()
	m.states = []toolState{{}, {Tool: tl, Installed: "0.9.0"}}
	m.cursor = 1
	m.state = list
	for _, step := range []struct{ key, want string }{{"l", "已锁定 0.9.0"}, {"e", "已停用"}, {"enter", "已锁定 0.9.0"}, {"l", ""}} {
		m.localReady = true
		key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(step.key)}
		if step.key == "enter" {
			key.Type = tea.KeyEnter
			key.Runes = nil
		}
		next, _ := m.handleKey(key)
		m = next.(tuiModel)
		p, err := loadPolicy(tl)
		if err != nil || p.label() != step.want {
			t.Fatalf("%s: %v %v", step.key, p, err)
		}
	}
	next, _ := m.Update(execDoneMsg{})
	if got := next.(tuiModel); got.state != list || got.cursor != 1 {
		t.Fatal("lost selection")
	}
}

func TestRejectInvalidStagedPlugin(t *testing.T) {
	isolateConfig(t)
	dir := t.TempDir()
	oldCache := userCacheDir
	userCacheDir = func() (string, error) { return dir, nil }
	defer func() { userCacheDir = oldCache }()
	tl := tool{Key: "fake", Repo: "hongmengchen/fake", Binary: "fake", PluginSince: "0.1.0", Checksums: true, Platforms: []string{runtime.GOOS + "/" + runtime.GOARCH}}
	target := filepath.Join(t.TempDir(), binaryName(tl, runtime.GOOS))
	if err := os.WriteFile(target, []byte("working"), 0700); err != nil {
		t.Fatal(err)
	}
	// A corrupted cache entry must not replace or execute over the working binary.
	cache, err := cachedBinary(tl, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cache, bytes.Repeat([]byte("X"), 100001), 0600); err != nil {
		t.Fatal(err)
	}
	srv := fakeReleaseServer(t, nil, strings.Repeat("0", 64))
	defer srv.Close()
	old := releaseAssetURL
	releaseAssetURL = func(repo, tag, asset string) string { return srv.URL + "/download/" + tag + "/" + asset }
	defer func() { releaseAssetURL = old }()
	if _, err := installTool(toolState{Tool: tl, Path: target, Latest: "9.9.9"}, nil); err == nil {
		t.Fatal("accepted corrupted cache")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "working" {
		t.Fatal("lost working binary")
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatal("stale cache")
	}
}

func TestDisabledAndLockedSummary(t *testing.T) {
	isolateConfig(t)
	m := listTestModel(8)
	tl, _ := toolByKey("argo-token")
	st := toolState{Tool: tl, Path: "installed", Plugin: pluginPolicy{Disabled: true}}
	m.states = []toolState{st, {Tool: tool{Key: "locked"}, Plugin: pluginPolicy{Locked: "1.0.0"}, Installed: "1.0.0"}}
	m.localReady = true
	m.cursor = 0
	for _, compact := range []bool{true, false} {
		got := plainText(m.viewListBody(compact, 0))
		for _, want := range []string{"1 个已停用", "1 个已锁定", "按 e 启用"} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %s: %s", want, got)
			}
		}
		if strings.Contains(got, "未安装") || strings.Contains(got, "按 enter 安装") {
			t.Error(got)
		}
	}
	if info := toolInfoFor(st); info.Headline != "已停用" {
		t.Fatal(info)
	}
}
