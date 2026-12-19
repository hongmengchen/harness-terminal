package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// prefetchChangelogs 并发抓所有工具的更新日志，只用来填卡片预览，失败静默
func (m tuiModel) prefetchChangelogs() tea.Cmd {
	// Each sequence emits previews progressively, without starting one request
	// per configured tool at once.
	lanes := make([][]tea.Cmd, min(4, len(m.states)))
	for i, st := range m.states {
		lane := i % len(lanes)
		lanes[lane] = append(lanes[lane], changelogCmd(st.Tool, changelogVersionLimit, m.scanGen, true))
	}
	cmds := make([]tea.Cmd, 0, len(lanes))
	for _, lane := range lanes {
		cmds = append(cmds, tea.Sequence(lane...))
	}
	return tea.Batch(cmds...)
}

// changelogCmd 拉一个工具的更新日志；prefetch 时只用来填列表预览
func changelogCmd(t tool, limit, gen int, prefetch bool) tea.Cmd {
	return func() tea.Msg {
		entries, err := fetchChangelog(t, limit)
		return changelogMsg{key: t.Key, entries: entries, err: err, gen: gen, prefetch: prefetch}
	}
}

func (m tuiModel) toolList() []tool {
	tools := make([]tool, len(m.states))
	for i, st := range m.states {
		tools[i] = st.Tool
	}
	return tools
}

// localInspectCmd 只扫本机，几乎立刻返回，首屏不用等网络
func localInspectCmd(tools []tool, gen int) tea.Cmd {
	return func() tea.Msg {
		states, err := inspectLocalAll(tools)
		return localDoneMsg{gen: gen, states: states, err: err}
	}
}

// latestCheckCmd 并发问 GitHub，每查到一个就发一条，卡片逐个刷新
func latestCheckCmd(tools []tool, ch chan tea.Msg, gen int) tea.Cmd {
	return func() tea.Msg {
		parallelChecks(len(tools), func(i int) {
			t := tools[i]
			tag, err := latestTag(t)
			msg := latestDoneMsg{gen: gen, key: t.Key, err: err}
			if err == nil {
				msg.ver = strings.TrimPrefix(tag, "v")
			}
			// startLatestCheck reserves one slot per target.
			ch <- msg
		})
		close(ch)
		return nil // 结束信号由 waitLatest 在通道关闭时发出
	}
}

func waitLatest(ch chan tea.Msg, gen int) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return latestClosedMsg{gen: gen}
		}
		return msg
	}
}

// skillCmd 装 hmck 自己的 skill，并刷新已安装工具的 skill
func skillCmd() tea.Cmd {
	return func() tea.Msg {
		var lines []resultLine
		path, changed, fresh, err := installSkill("")
		if err != nil {
			lines = append(lines, resultLine{text: "安装 hmck skill 失败: " + err.Error(), ok: false})
			return skillDoneMsg{lines: lines}
		}
		switch {
		case fresh:
			lines = append(lines, resultLine{text: "hmck skill 已安装: " + shortenHome(path), ok: true})
		case changed:
			lines = append(lines, resultLine{text: "hmck skill 已更新: " + shortenHome(path), ok: true})
		default:
			lines = append(lines, resultLine{text: "hmck skill 已是最新: " + shortenHome(path), ok: true})
		}
		done, failed := refreshToolSkills(false)
		if len(done) > 0 {
			lines = append(lines, resultLine{text: "已刷新 " + strings.Join(done, "、") + " 的 skill", ok: true})
		}
		if len(failed) > 0 {
			lines = append(lines, resultLine{text: "没刷新成功（版本太旧？）: " + strings.Join(failed, "、"), ok: false})
		}
		return skillDoneMsg{lines: lines}
	}
}

// installCmd 装一个工具。下载的字节进度经 ch 回给 TUI——装一个工具也要有进度条，
// 大文件要下十几秒，光转个圈看不出是在动还是卡住了
func installCmd(st toolState, ch chan tea.Msg, gen int) tea.Cmd {
	return func() tea.Msg {
		defer close(ch)
		v, err := installTool(st, progressReporter(ch, gen, 0, 0))
		return installDoneMsg{key: st.Tool.Key, from: st.Installed, version: v, err: err}
	}
}

// progressReporter 把下载回调接成进度消息。通道满了就丢掉这一帧：
// 下载在另一个 goroutine 里跑，不能因为界面还没来得及读就卡住下载
func progressReporter(ch chan tea.Msg, gen, index, total int) progressFunc {
	return func(done, bytes int64) {
		select {
		case ch <- progMsg{gen: gen, index: index, total: total, done: done, bytes: bytes}:
		default:
		}
	}
}

// addToolMsg 是「新增工具」跑完的结果：读到了发布就顺手把平台和校验方式记准
type addToolMsg struct {
	t   tool
	err error
}

// addToolCmd 和三件事的 `hmck add` 走同一套：先看发布里的资产推平台，
// 读不到就按常见平台记，写进本机配置，随后由调用方接着装
func addToolCmd(t tool) tea.Cmd {
	return func() tea.Msg {
		info, err := fetchReleaseInfo(t.Repo)
		if err != nil {
			t.Platforms = append([]string(nil), defaultPlatforms...)
		} else {
			t.Platforms = inferPlatforms(t.Key, info.Assets)
			if len(t.Platforms) == 0 {
				t.Platforms = append([]string(nil), defaultPlatforms...)
			}
			if hasChecksums(info.Assets) {
				t.Checksums = true
			}
		}
		if _, err := addCustomTool(t, false); err != nil {
			return addToolMsg{err: err}
		}
		t.Custom = true
		if err := normalizeCustom(&t); err != nil {
			return addToolMsg{err: err}
		}
		return addToolMsg{t: t}
	}
}

// catalogMsg 是工具目录读回来的结果；gen 不对就说明用户又按了 r，旧结果丢掉
type catalogMsg struct {
	gen int
	res catalogResult
}

func catalogFetchCmd(gen int) tea.Cmd {
	return func() tea.Msg { return catalogMsg{gen: gen, res: loadCatalog()} }
}

// catalogAddMsg 是从目录里挑中一个还没加入的工具：先写进本机配置，再开装
type catalogAddMsg struct {
	t   tool
	err error
}

// catalogAddCmd 直接用目录里写好的平台和校验方式入册，不再去问一次发布：
// 目录是维护的人挑过的，按它写的装才对得上
func catalogAddCmd(t tool) tea.Cmd {
	return func() tea.Msg {
		t.Custom = true
		if err := normalizeCustom(&t); err != nil {
			return catalogAddMsg{err: err}
		}
		if _, err := addCustomTool(t, false); err != nil {
			return catalogAddMsg{err: err}
		}
		return catalogAddMsg{t: t}
	}
}

func uninstallCmd(t tool, keepSkill bool) tea.Cmd {
	return func() tea.Msg {
		return uninstallDoneMsg{res: uninstallTool(t, keepSkill)}
	}
}

// upgradeAllCmd 依次升级所有可升级的工具，边跑边把进度发到通道里
func upgradeAllCmd(targets []toolState, ch chan tea.Msg, gen int) tea.Cmd {
	return func() tea.Msg {
		defer close(ch)
		results := make([]installResult, 0, len(targets))
		for i, st := range targets {
			select {
			case ch <- batchProgressMsg{gen: gen, index: i + 1, total: len(targets), key: st.Tool.Key}:
			default:
			}
			v, err := installTool(st, progressReporter(ch, gen, i+1, len(targets)))
			results = append(results, installResult{key: st.Tool.Key, from: st.Installed, to: v, err: err})
		}
		return batchDoneMsg{gen: gen, results: results}
	}
}

// downloadAllCmd 只下载并校验，不替换；结果进 staged，等用户按 u/U 再装
func downloadAllCmd(targets []toolState, ch chan tea.Msg, gen int) tea.Cmd {
	return func() tea.Msg {
		defer close(ch)
		results := make([]downloadResult, 0, len(targets))
		for i, st := range targets {
			select {
			case ch <- batchProgressMsg{gen: gen, index: i + 1, total: len(targets), key: st.Tool.Key}:
			default:
			}
			_, ver, err := fetchTool(st, progressReporter(ch, gen, i+1, len(targets)))
			results = append(results, downloadResult{key: st.Tool.Key, ver: ver, err: err})
		}
		return downloadDoneMsg{gen: gen, results: results}
	}
}

func waitUpd(ch chan tea.Msg, gen int) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return batchClosedMsg{gen: gen}
		}
		return msg
	}
}

// launchCmd 启动一份已经在本机上的工具。path 由调用方决定：优先 hmck 装的那份，
// 没有就用 PATH 上别人装的那份（brew 的 glab），不会顺手装个新的
func launchCmd(t tool, path string) tea.Cmd {
	if err := allowPlugin(t, false); err != nil {
		return func() tea.Msg { return execDoneMsg{err: err} }
	}
	cmd := exec.Command(path)
	if t.PluginSince != "" {
		cmd.Env = append(os.Environ(), "HMCK_PLUGIN_PROTOCOL=1")
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execDoneMsg{err: err}
	})
}

// autoSyncCmd 在工具退出后把可能改过的配置推上去；没开同步时几乎立刻返回。
func autoSyncCmd() tea.Cmd {
	return func() tea.Msg {
		msg, err := autoSyncPush()
		return syncDoneMsg{msg: msg, err: err}
	}
}

// ghCheckCmd 看一眼本机的 gh 装没装、登录没登录，结果回到同步页
func ghCheckCmd() tea.Cmd {
	return func() tea.Msg {
		st := inspectGH()
		return ghCheckMsg{found: st.Found, loggedIn: st.LoggedIn, version: st.Version}
	}
}

// syncRunCmd 在后台跑一次同步动作。pass 由同步页输入框直接传进来，
// 不经过终端读密码——alt screen 正开着，term.ReadPassword 会打架。
func syncRunCmd(action, pass string) tea.Cmd {
	return func() tea.Msg {
		switch action {
		case "push", "forcepush":
			msg, err := syncPush(syncOptions{pass: pass, force: action == "forcepush", quiet: true})
			return syncActionMsg{action: action, msg: msg, err: err}
		case "pull":
			msg, err := syncPull(syncOptions{pass: pass})
			return syncActionMsg{action: action, msg: msg, err: err, reload: err == nil}
		case "preview":
			var preview []syncPreviewFile
			msg, err := syncPullWithPreview(syncOptions{pass: pass, dryRun: true}, &preview)
			return syncActionMsg{action: action, msg: msg, err: err, preview: preview}
		case "forcepull":
			msg, err := syncPull(syncOptions{pass: pass, force: true})
			return syncActionMsg{action: action, msg: msg, err: err, reload: err == nil}
		case "devices":
			msg, err := refreshSyncDevices()
			return syncActionMsg{action: action, msg: msg, err: err}
		case "off":
			repo, err := disableSync()
			if err != nil {
				return syncActionMsg{action: action, err: err}
			}
			msg := "已忘掉本机的仓库和同步密钥（远端数据没动）"
			if repo != "" {
				msg += "；远端 " + repo + " 里的数据还在"
			}
			return syncActionMsg{action: action, msg: msg}
		}
		return syncActionMsg{action: action, err: fmt.Errorf("未知的同步动作 %q", action)}
	}
}

// autoSyncAsync 在后台把改过的配置推一次。单独抽出来是为了测试：
// 真实运行时是 goroutine，测试里换成空函数，免得没跑完的推送漏到下一个用例。
var autoSyncAsync = func() { go autoSyncPush() }

// refreshSyncLine 用本机的 sync.json 重算列表上那一行同步状态
func (m *tuiModel) refreshSyncLine() {
	st, err := loadSyncState()
	if err != nil || !syncEnabled(st) {
		m.syncLine = ""
		return
	}
	line := "同步 " + st.Repo + " · 工具退出后自动推 · y 管理"
	if st.LastPush != "" {
		line += " · 上次推送 " + st.LastPush
	}
	m.syncLine = line
}

// reloadConfigFromDisk 在 pull 之后重读配置和工具清单：
// 远端可能改了工具列表和开关，页面得跟着变
func (m *tuiModel) reloadConfigFromDisk() tea.Cmd {
	if cfg, err := loadConfig(); err == nil {
		m.cfg = cfg
		m.cfgErr = ""
	} else {
		m.cfgErr = err.Error()
	}
	if tools, err := allTools(); err == nil {
		m.states = make([]toolState, len(tools))
		for i, t := range tools {
			m.states[i] = toolState{Tool: t}
		}
		m.clampCursor()
	}
	m.scanGen++
	m.localReady = false
	m.checkedAt = time.Time{}
	m.chkGen++
	m.pending = map[string]bool{}
	return tea.Batch(m.spin.Tick, localInspectCmd(m.toolList(), m.scanGen))
}
