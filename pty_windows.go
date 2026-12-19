//go:build windows

package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Probe exports before calling x/sys's lazy wrappers: on older Windows the
// wrappers panic on first use. Direct foreground execution remains available.
var paneSupported = func() bool {
	dll := windows.NewLazySystemDLL("kernel32.dll")
	for _, name := range []string{"CreatePseudoConsole", "ResizePseudoConsole", "ClosePseudoConsole"} {
		if dll.NewProc(name).Find() != nil {
			return false
		}
	}
	return true
}()

func consoleSize(cols, rows int) (windows.Coord, error) {
	if cols < 1 || rows < 1 || cols > math.MaxInt16 || rows > math.MaxInt16 {
		return windows.Coord{}, fmt.Errorf("无效终端尺寸 %d×%d", cols, rows)
	}
	return windows.Coord{X: int16(cols), Y: int16(rows)}, nil
}

type windowsChild struct {
	input, output *os.File
	done          chan struct{}
	err           error // published by closing done

	mu      sync.Mutex // protects the two handles against concurrent teardown
	console windows.Handle
	job     windows.Handle
}

func openChild(path string, cols, rows int) (ptyChild, error) {
	if !paneSupported {
		return nil, errors.New("当前 Windows 不支持 ConPTY，请用 Enter 全屏打开")
	}
	size, err := consoleSize(cols, rows)
	if err != nil {
		return nil, err
	}
	// ConPTY requires synchronous pipes. None of these ends should be
	// inherited by the client. It gets console handles from conhost.
	in, input, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	output, out, err := os.Pipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	defer out.Close()

	c := &windowsChild{input: input, output: output, done: make(chan struct{})}
	if err := c.start(path, size, in, out); err != nil {
		input.Close()
		output.Close()
		c.release()
		return nil, fmt.Errorf("启动 ConPTY 失败: %w", err)
	}
	return c, nil
}

func (c *windowsChild) start(path string, size windows.Coord, in, out *os.File) error {
	// Use the selected executable directly, including spaces and Unicode.
	// Never pass the tool path through cmd.exe or another command parser.
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{path}))
	if err != nil {
		return err
	}
	env := consoleEnvironment()

	if err := windows.CreatePseudoConsole(size, windows.Handle(in.Fd()), windows.Handle(out.Fd()), 0, &c.console); err != nil {
		return fmt.Errorf("CreatePseudoConsole: %w", err)
	}
	c.job, err = windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(c.job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return fmt.Errorf("SetInformationJobObject: %w", err)
	}

	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return err
	}
	defer attrs.Delete()
	// Unlike JobList, the HPCON attribute takes the opaque pointer itself,
	// not the address of the HANDLE holding it. See WinCon.h.
	hpc := *(*unsafe.Pointer)(unsafe.Pointer(&c.console))
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, hpc, unsafe.Sizeof(c.console)); err != nil {
		return fmt.Errorf("ConPTY 属性: %w", err)
	}
	// WinBase.h: ProcThreadAttributeValue(ProcThreadAttributeJobList, FALSE, TRUE, FALSE).
	// Attach atomically at creation, before the plugin can spawn any children.
	const jobList = 0x0002000d
	if err := attrs.Update(jobList, unsafe.Pointer(&c.job), unsafe.Sizeof(c.job)); err != nil {
		return fmt.Errorf("作业对象属性: %w", err)
	}
	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.ProcThreadAttributeList = attrs.List()
	// Leave all three standard handles NULL so conhost supplies them even
	// when the parent uses redirected streams (microsoft/terminal#11276).
	si.Flags = windows.STARTF_USESHOWWINDOW | windows.STARTF_USESTDHANDLES
	si.ShowWindow = windows.SW_HIDE
	var pi windows.ProcessInformation
	const flags = windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT
	if err := windows.CreateProcess(app, line, nil, nil, false, flags, &env[0], nil, &si.StartupInfo, &pi); err != nil {
		return fmt.Errorf("CreateProcess: %w", err)
	}
	windows.CloseHandle(pi.Thread)
	go c.reap(pi.Process)
	return nil
}

func consoleEnvironment() []uint16 {
	// Cmd.Environ deduplicates case-insensitively on Windows and preserves
	// special drive variables. CreateProcess needs a sorted, double-NUL block.
	cmd := exec.Cmd{Env: paneEnvironment()}
	env := cmd.Environ()
	sort.Slice(env, func(i, j int) bool { return strings.ToUpper(env[i]) < strings.ToUpper(env[j]) })
	return utf16.Encode([]rune(strings.Join(env, "\x00") + "\x00\x00"))
}

// Don't wait for output EOF to reap: conhost can keep the pipe open until
// ClosePseudoConsole. Older Windows can also block inside that call until the
// last output has been read, so the pane keeps draining on a separate goroutine.
func (c *windowsChild) reap(process windows.Handle) {
	_, err := windows.WaitForSingleObject(process, windows.INFINITE)
	if err == nil {
		var code uint32
		err = windows.GetExitCodeProcess(process, &code)
		if err == nil && code != 0 {
			err = fmt.Errorf("退出码 %d", code)
		}
	}
	windows.CloseHandle(process)
	c.release()
	c.input.Close()
	c.err = err
	close(c.done)
}

func (c *windowsChild) release() {
	c.mu.Lock()
	job, console := c.job, c.console
	c.job, c.console = 0, 0
	c.mu.Unlock()
	if job != 0 {
		windows.CloseHandle(job)
	}
	if console != 0 {
		windows.ClosePseudoConsole(console)
	}
}

func (c *windowsChild) Read(b []byte) (int, error)  { return c.output.Read(b) }
func (c *windowsChild) Write(b []byte) (int, error) { return c.input.Write(b) }

func (c *windowsChild) Resize(cols, rows int) error {
	size, err := consoleSize(cols, rows)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.console == 0 {
		return os.ErrClosed
	}
	return windows.ResizePseudoConsole(c.console, size)
}

func (c *windowsChild) Kill() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.job == 0 {
		return nil
	}
	return windows.TerminateJobObject(c.job, 1)
}

// Called by the output pump after EOF.
func (c *windowsChild) Wait() error {
	<-c.done
	c.output.Close()
	return c.err
}
