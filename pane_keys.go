package main

import (
	"unicode/utf16"

	tea "github.com/charmbracelet/bubbletea"
)

// Only reserve host shortcuts on real key strokes. Pasted text (including
// "tab", "q", etc.) must never turn into a management command.
func (m *tuiModel) handlePaneKey(k tea.KeyMsg) bool {
	p := m.pane
	if !k.Alt && !k.Paste {
		switch k.Type {
		case tea.KeyTab:
			p.highSurrogate = 0
			p.busy.Store(false)
			p.focused = !p.focused && !p.exited
			p.full = false
			return true
		case tea.KeyEsc:
			if !p.focused {
				m.closePane()
				return true
			}
		case tea.KeyF6:
			if !p.exited {
				p.full = !p.full && m.paneFits()
				p.focused = true
			}
			return true
		case tea.KeyF7:
			if p.focused {
				p.write([]byte{'\t'})
				return true
			}
		}
	}
	if !p.focused {
		return false
	}
	if k.Type == tea.KeyRunes && k.Paste && p.input != nil {
		p.term.Paste(string(k.Runes))
		return true
	}
	// Windows console input records can carry the high and low halves of
	// a non-BMP character in separate key messages.
	if k.Type == tea.KeyRunes && len(k.Runes) == 1 {
		r := k.Runes[0]
		if r >= 0xd800 && r <= 0xdbff {
			p.highSurrogate = r
			return true
		}
		if p.highSurrogate != 0 && utf16.IsSurrogate(r) {
			k.Runes = []rune{utf16.DecodeRune(p.highSurrogate, r)}
		}
	}
	p.highSurrogate = 0
	p.write(paneKeyBytes(k))
	return true
}

func paneKeyBytes(k tea.KeyMsg) []byte {
	var s string
	switch {
	case k.Type == tea.KeyRunes:
		s = string(k.Runes)
	case k.Type == tea.KeySpace:
		s = " "
	case k.Type >= tea.KeyCtrlAt && k.Type <= tea.KeyCtrlUnderscore || k.Type == tea.KeyBackspace:
		s = string(rune(k.Type))
	case k.Type <= tea.KeyF1 && k.Type >= tea.KeyF20:
		s = functionKeys[tea.KeyF1-k.Type]
	default:
		s = specialKeys[k.Type]
	}
	if k.Alt && s != "" {
		s = "\x1b" + s
	}
	return []byte(s)
}

var functionKeys = [...]string{
	"\x1bOP", "\x1bOQ", "\x1bOR", "\x1bOS", "\x1b[15~",
	"\x1b[17~", "\x1b[18~", "\x1b[19~", "\x1b[20~", "\x1b[21~",
	"\x1b[23~", "\x1b[24~", "\x1b[25~", "\x1b[26~", "\x1b[28~",
	"\x1b[29~", "\x1b[31~", "\x1b[32~", "\x1b[33~", "\x1b[34~",
}

var specialKeys = map[tea.KeyType]string{
	tea.KeyUp: "\x1b[A", tea.KeyDown: "\x1b[B", tea.KeyRight: "\x1b[C", tea.KeyLeft: "\x1b[D",
	tea.KeyHome: "\x1b[H", tea.KeyEnd: "\x1b[F", tea.KeyShiftTab: "\x1b[Z",
	tea.KeyPgUp: "\x1b[5~", tea.KeyPgDown: "\x1b[6~", tea.KeyInsert: "\x1b[2~", tea.KeyDelete: "\x1b[3~",
	tea.KeyCtrlPgUp: "\x1b[5;5~", tea.KeyCtrlPgDown: "\x1b[6;5~",
	tea.KeyShiftUp: "\x1b[1;2A", tea.KeyShiftDown: "\x1b[1;2B",
	tea.KeyShiftRight: "\x1b[1;2C", tea.KeyShiftLeft: "\x1b[1;2D",
	tea.KeyShiftHome: "\x1b[1;2H", tea.KeyShiftEnd: "\x1b[1;2F",
	tea.KeyCtrlUp: "\x1b[1;5A", tea.KeyCtrlDown: "\x1b[1;5B",
	tea.KeyCtrlRight: "\x1b[1;5C", tea.KeyCtrlLeft: "\x1b[1;5D",
	tea.KeyCtrlHome: "\x1b[1;5H", tea.KeyCtrlEnd: "\x1b[1;5F",
	tea.KeyCtrlShiftUp: "\x1b[1;6A", tea.KeyCtrlShiftDown: "\x1b[1;6B",
	tea.KeyCtrlShiftRight: "\x1b[1;6C", tea.KeyCtrlShiftLeft: "\x1b[1;6D",
	tea.KeyCtrlShiftHome: "\x1b[1;6H", tea.KeyCtrlShiftEnd: "\x1b[1;6F",
}
