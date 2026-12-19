package main

import (
	tea "github.com/charmbracelet/bubbletea"
)

func (m tuiModel) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.state {
	case working:
		return m, nil

	case list:
		switch k.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.states)-1 {
				m.cursor++
			}
		case "enter":
			if !m.localReady || len(m.states) == 0 {
				return m, nil
			}
			return m.enterSelected()
		case "e", "l":
			st, ok := m.selectedState()
			if !m.localReady || !ok || st.Tool.PluginSince == "" {
				return m, nil
			}
			action := "disable"
			if k.String() == "l" {
				if st.Plugin.Locked != "" {
					action = "unlock"
				} else {
					action = "lock"
				}
			} else if st.Plugin.Disabled {
				action = "enable"
			}
			return m.setPlugin(st, action)
		case "u":
			if m.localReady && len(m.states) > 0 {
				return m.upgradeOne(m.states[m.cursor])
			}
		case "U":
			if !m.localReady {
				return m, nil
			}
			return m.startUpgradeAll()
		case "a":
			m.cfg.AutoDownload = !m.cfg.AutoDownload
			if !m.cfg.AutoDownload {
				m.cfg.AutoInstall = false
			}
			m.saveCfg()
			if m.cfg.AutoDownload {
				return m.startAutoDownload()
			}
		case "A":
			m.cfg.AutoInstall = !m.cfg.AutoInstall
			if m.cfg.AutoInstall {
				m.cfg.AutoDownload = true
				m.saveCfg()
				if m.hasBehind() {
					return m.startUpgradeAll()
				}
				return m, nil
			}
			m.saveCfg()
		case "g":
			if !m.localReady || len(m.states) == 0 {
				return m, nil
			}
			return m.startNotes()
		case "i":
			if !m.localReady || len(m.states) == 0 {
				return m, nil
			}
			return m.startInfo()
		case "p":
			// 右侧半屏：选中自己的工具时开/关；选中别的行就当没这个键，
			// 提示栏也不会摆它
			if !m.localReady || len(m.states) == 0 {
				return m, nil
			}
			st := m.states[m.cursor]
			if m.pane != nil {
				m.closePane()
				return m, nil
			}
			if st.Tool.TUI && toolCopy(st) != "" {
				return m.openPane(st)
			}
		case "d":
			if !m.localReady || len(m.states) == 0 {
				return m, nil
			}
			return m.startUninstall(m.states[m.cursor])
		case "s":
			m.state = working
			m.workText = "正在安装 agent skill…"
			return m, tea.Batch(m.spin.Tick, skillCmd())
		case "n":
			m.state = catalog
			if m.cat.loaded || m.cat.loading {
				return m, nil
			}
			return m.startCatalog()
		case "y":
			m.state = syncPage
			m.sync = syncView{}
			return m, ghCheckCmd()
		case "r":
			return m.refresh()
		case "q", "esc":
			m.closePane()
			return m, tea.Quit
		}

	case result:
		// 刚把自己卸载了：这进程还能跑，但没有下次了，看完结果就退出
		if m.exitOnResult {
			return m, tea.Quit
		}
		// 结果页的版本状态在结果消息里已经更新过，回列表直接切屏即可；
		// 再重扫一遍会把刚升级的 hmck 自己读回运行中的旧版本，也会让页面一直停在结果页
		if k.String() == "q" || k.String() == "esc" {
			return m, tea.Quit
		}
		m.state = list
		return m, nil

	case confirmUninstall:
		// 要敲工具名：q 之类的键得能打进输入框，所以退出只认 ctrl+c
		switch {
		case k.String() == "ctrl+c":
			return m, tea.Quit
		case k.String() == "esc":
			m.state = list
			m.confirm = uninstallView{}
			return m, nil
		case k.String() == "enter":
			if !m.confirm.nameMatches() {
				m.confirm.err = "名字不对，没删。照着上面那行敲 " + m.confirm.tool.Tool.Key
				return m, nil
			}
			st := m.confirm.tool
			m.state = working
			m.workText = "正在卸载 " + st.Tool.Key + "…"
			return m, tea.Batch(m.spin.Tick, uninstallCmd(st.Tool, false))
		case k.String() == "backspace":
			if r := []rune(m.confirm.typed); len(r) > 0 {
				m.confirm.typed = string(r[:len(r)-1])
			}
			m.confirm.err = ""
			return m, nil
		case k.Type == tea.KeyRunes:
			// 工具名都不长，限制一下长度；粘贴进来一长串也不至于撑破页面
			if r := []rune(m.confirm.typed); len(r) < 64 {
				m.confirm.typed += string(k.Runes)
			}
			m.confirm.err = ""
			return m, nil
		}
		return m, nil

	case addTool:
		// 和卸载确认页一样，q 之类的键要能打进输入框，退出只认 ctrl+c
		switch {
		case k.String() == "ctrl+c":
			return m, tea.Quit
		case k.String() == "esc":
			m.state = list
			m.add = addView{}
			return m, nil
		case k.String() == "tab", k.String() == "down":
			m.add.field = (m.add.field + 1) % 3
			return m, nil
		case k.String() == "shift+tab", k.String() == "up":
			m.add.field = (m.add.field + 2) % 3
			return m, nil
		case k.String() == "enter":
			return m.submitAdd()
		case k.String() == "backspace":
			m.add.backspace()
			m.add.err = ""
			return m, nil
		case k.Type == tea.KeyRunes:
			m.add.insert(string(k.Runes))
			m.add.err = ""
			return m, nil
		}
		return m, nil

	case catalog:
		switch k.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc":
			m.state = list
			return m, nil
		case "up", "k":
			if m.cat.cursor > 0 {
				m.cat.cursor--
			}
		case "down", "j":
			if m.cat.cursor < len(m.catalogRows())-1 {
				m.cat.cursor++
			}
		case "home":
			m.cat.cursor = 0
		case "end":
			m.cat.cursor = max(0, len(m.catalogRows())-1)
		case "a":
			// 目录里没有的，走原来的按仓库添加
			m.state = addTool
			m.add = addView{}
		case "r":
			return m.startCatalog()
		case "enter":
			return m.catalogInstall()
		}
		return m, nil

	case notes:
		switch k.String() {
		case "up", "k":
			m.note.scroll--
		case "down", "j":
			m.note.scroll++
		case "pgup", "b":
			m.note.scroll -= m.notesHeight()
		case "pgdown", "f", " ":
			m.note.scroll += m.notesHeight()
		case "home":
			m.note.scroll = 0
		case "end":
			m.note.scroll = m.notesMaxScroll()
		case "r":
			return m.reloadNotes()
		case "enter", "esc":
			m.state = list
			m.note = notesView{}
			return m, nil
		case "q":
			return m, tea.Quit
		}
		m.note.scroll = clampInt(m.note.scroll, 0, m.notesMaxScroll())
		return m, nil

	case infoPage:
		switch k.String() {
		case "enter", "esc":
			m.state = list
			m.info = infoView{}
			return m, nil
		case "g":
			return m.startNotesFor(m.info.tool)
		case "u":
			return m.upgradeOne(m.stateOf(m.info.tool.Key))
		case "d":
			return m.startUninstall(m.stateOf(m.info.tool.Key))
		case "r":
			return m.refresh() // 留在信息页，数据回来后原地刷新
		case "q":
			return m, tea.Quit
		}

	case syncPage:
		return m.handleSyncKey(k)
	}
	return m, nil
}

// syncItem 是同步页菜单里的一项
type syncItem struct {
	action string
	label  string
	desc   string
}
