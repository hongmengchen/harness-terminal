package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Plugin descriptors are reviewed at build time. A remote catalog or custom
// repository cannot register a native plugin or add a post-install command.
//
//go:embed plugins/*.json
var manifests embed.FS

type pluginManifest struct {
	Schema                                              int
	ID, Name, Description, Version, Repository, Runtime string
	Engines                                             struct{ HarnessTerminal int }
	Contributes                                         struct {
		Launch string
		Skill  bool
	}
	Platforms []string
}

func decodeManifest(data []byte, id, version string) (pluginManifest, error) {
	var m pluginManifest
	if len(data) > 16384 || json.Unmarshal(data, &m) != nil || m.Schema != 1 || m.ID != id ||
		m.Repository != "hongmengchen/"+id || m.Version == "" || m.Version != version ||
		m.Runtime != "tui" || m.Engines.HarnessTerminal != 1 || m.Contributes.Launch != "foreground" ||
		!m.Contributes.Skill || m.Name == "" || len(m.Platforms) == 0 {
		return m, fmt.Errorf("%s 插件清单不匹配或协议不兼容", id)
	}
	return m, nil
}

func bundledPlugins() []tool {
	entries, err := manifests.ReadDir("plugins")
	if err != nil {
		panic(err)
	}
	result := make([]tool, 0, len(entries))
	for _, entry := range entries {
		data, err := manifests.ReadFile("plugins/" + entry.Name())
		if err != nil {
			panic(err)
		}
		var info struct{ Version string }
		if err := json.Unmarshal(data, &info); err != nil {
			panic(err)
		}
		_, id, _ := strings.Cut(strings.TrimSuffix(entry.Name(), ".json"), "-")
		m, err := decodeManifest(data, id, info.Version)
		if err != nil {
			panic(err)
		}
		t := tool{Key: id, Binary: id, Name: id, Desc: m.Description, Repo: m.Repository, Kind: kindOwn, TUI: true, PluginSince: m.Version,
			Platforms: m.Platforms, Checksums: true, Skill: m.Contributes.Skill, PostInstall: []string{"skill", "--quiet"}}
		// Sync paths and status probes are host policy, never supplied by plugins.
		switch id {
		case "kube-token":
			t.SyncPaths = []string{"config:kube-token/config.yaml"}
		case "npm-token":
			t.SyncPaths = []string{"config:npm-token/config.json"}
		case "argo-token":
			t.SyncPaths = []string{"config:argo-token/config.json", "home:.argocd/token"}
			t.Status, t.StatusSource = true, "argocd"
		}
		result = append(result, t)
	}
	return result
}

// A plugin's policy only applies to this launcher. No tool configuration or
// secret is stored here, and a damaged policy must not enable auto-upgrades.
type pluginPolicy struct {
	Disabled bool   `json:"disabled,omitempty"`
	Locked   string `json:"locked,omitempty"`
}

func policyFile(t tool) (string, error) {
	p, err := configPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "plugins", t.Key+".json"), nil
}

func loadPolicy(t tool) (pluginPolicy, error) {
	if t.PluginSince == "" {
		return pluginPolicy{}, nil
	}
	p, err := policyFile(t)
	if err != nil {
		return pluginPolicy{Disabled: true}, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return pluginPolicy{}, nil
	}
	var policy *pluginPolicy
	if err != nil || json.Unmarshal(data, &policy) != nil || policy == nil {
		return pluginPolicy{Disabled: true}, fmt.Errorf("请检查插件设置 %s", p)
	}
	return *policy, nil
}

func changePolicy(t tool, action, installed string) (pluginPolicy, error) {
	if t.PluginSince == "" {
		return pluginPolicy{}, errors.New("仅适用于内置 TUI 插件")
	}
	p, err := loadPolicy(t)
	if err != nil {
		return p, err
	}
	switch action {
	case "enable":
		p.Disabled = false
	case "disable":
		p.Disabled = true
	case "lock":
		if p.Disabled || installed == "" {
			return p, errors.New("请先启用并安装插件")
		}
		p.Locked = installed
	case "unlock":
		p.Locked = ""
	default:
		return p, errors.New("未知插件操作")
	}
	file, err := policyFile(t)
	if err != nil {
		return p, err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return p, err
	}
	return p, writeFileAtomic(file, 0600, append(data, '\n'))
}

func (p pluginPolicy) label() string {
	if p.Disabled {
		return "已停用"
	}
	if p.Locked != "" {
		return "已锁定 " + p.Locked
	}
	return ""
}

func allowPlugin(t tool, upgrade bool) error {
	p, err := loadPolicy(t)
	if err != nil {
		return err
	}
	if p.Disabled {
		return fmt.Errorf("%s 已停用，请先启用", t.Key)
	}
	if p.Locked != "" {
		if upgrade {
			return fmt.Errorf("%s 已锁定 %s，请先解锁", t.Key, p.Locked)
		}
		path, ok := findTool(t)
		if !ok || installedVersion(t, path) != p.Locked {
			return fmt.Errorf("%s 的实际版本与锁定版本 %s 不符，请先解锁", t.Key, p.Locked)
		}
	}
	return nil
}

func runPlugin(args []string) int {
	if len(args) == 0 || args[0] == "list" {
		type item struct {
			ID        string `json:"id"`
			Enabled   bool   `json:"enabled"`
			Locked    string `json:"locked,omitempty"`
			Installed string `json:"installed,omitempty"`
			Protocol  int    `json:"protocol"`
		}
		var rows []item
		for _, t := range registry {
			if t.PluginSince == "" {
				continue
			}
			p, err := loadPolicy(t)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			row := item{t.Key, !p.Disabled, p.Locked, "", 1}
			if !p.Disabled {
				if bin, ok := findTool(t); ok {
					row.Installed = installedVersion(t, bin)
				}
			}
			rows = append(rows, row)
		}
		if len(args) == 2 && args[1] == "--json" {
			return printPlugins(rows)
		}
		if len(args) > 1 {
			return 2
		}
		for _, r := range rows {
			state := "已启用"
			if !r.Enabled {
				state = "已停用"
			} else if r.Installed == "" {
				state = "未安装"
			}
			if r.Locked != "" {
				state += " · 锁定 " + r.Locked
			}
			fmt.Printf("%-14s %-12s %s\n", r.ID, r.Installed, state)
		}
		return 0
	}
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "hmck plugin list [--json] | enable|disable|lock|unlock <工具>")
		return 2
	}
	t, ok := toolByKey(args[1])
	if !ok || t.PluginSince == "" {
		fmt.Fprintln(os.Stderr, "未找到内置 TUI 插件")
		return 2
	}
	installed := ""
	if args[0] == "lock" {
		if p, err := loadPolicy(t); err == nil && !p.Disabled {
			if path, ok := findTool(t); ok {
				installed = installedVersion(t, path)
			}
		}
	}
	p, err := changePolicy(t, args[0], installed)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	label := p.label()
	if label == "" {
		label = "已启用 · 未锁定"
	}
	fmt.Println(t.Key, label)
	return 0
}

func printPlugins(v any) int {
	if err := json.NewEncoder(os.Stdout).Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// Check the actual staged executable after SHA256 verification, before the
// atomic rename. Only official binaries implement this read-only entry point.
func validateStagedPlugin(t tool, file, version string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, file, "--plugin-manifest")
	cmd.Env = append(os.Environ(), "HMCK_NO_MIGRATE=1")
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%s 无法读取新版本清单: %w", t.Key, err)
	}
	m, err := decodeManifest(data, t.Key, version)
	if err != nil {
		return err
	}
	if !supports(tool{Platforms: m.Platforms}, runtime.GOOS, runtime.GOARCH) {
		return fmt.Errorf("%s 不支持本机平台", t.Key)
	}
	return nil
}
