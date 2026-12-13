package main

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"unsafe"
)

const shell = "cmd.exe"
const elevatedArg = "--cerebras-elevated"

// Layout of SHELLEXECUTEINFOW from shellapi.h.
type shellInfo struct {
	size, mask                        uint32
	hwnd                              uintptr
	verb, file, params, dir           *uint16
	show                              int32
	instance, idList, class, classKey uintptr
	hotKey                            uint32
	icon                              uintptr
	process                           windows.Handle
}

func elevate() {
	if elevatedChild {
		// ShellExecute may allocate a separate console for the elevated process.
		kernel := windows.NewLazySystemDLL("kernel32.dll")
		kernel.NewProc("FreeConsole").Call()
		if ok, _, _ := kernel.NewProc("AttachConsole").Call(0xffffffff); ok == 0 {
			kernel.NewProc("AllocConsole").Call()
		}
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout = f
			os.Stderr = f
			console = f
		}
		return
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		return
	}
	if err := launchElevated(); err != nil {
		fmt.Fprintln(os.Stderr, "Elevation failed, continuing as current user:", err)
	}
}

var elevatedChild bool

func init() {
	if len(os.Args) > 1 && os.Args[1] == elevatedArg {
		if !windows.GetCurrentProcessToken().IsElevated() || os.Getenv("CEREBRAS_API_KEY") == "" {
			os.Exit(125) // No task started. Parent can safely fall back.
		}
		elevatedChild = true
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}
}
func launchElevated() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	params := windows.ComposeCommandLine(append([]string{elevatedArg}, os.Args[1:]...))
	info := shellInfo{mask: 0x40 | 0x100 | 0x400, show: 1}
	info.size = uint32(unsafe.Sizeof(info))
	info.file, _ = windows.UTF16PtrFromString(exe)
	info.dir, _ = windows.UTF16PtrFromString(dir)
	info.params, _ = windows.UTF16PtrFromString(params)
	info.verb, _ = windows.UTF16PtrFromString("runas")
	ok, _, err := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return err
	}
	// Once launched, never replay a task on failure.
	code := uint32(1)
	if info.process != 0 {
		windows.WaitForSingleObject(info.process, windows.INFINITE)
		windows.GetExitCodeProcess(info.process, &code)
		windows.CloseHandle(info.process)
	}
	if code == 125 {
		return fmt.Errorf("administrator token or API key unavailable in elevated environment")
	}
	os.Exit(int(code))
	return nil
}

func execute(ctx context.Context, command string, out *capture) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	path := dir + "\\" + shell
	app, _ := windows.UTF16PtrFromString(path)
	line, err := windows.UTF16PtrFromString(`"` + path + `" /d /s /c "` + command + `"`)
	if err != nil {
		return err
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	defer w.Close()
	handle := windows.Handle(w.Fd())
	if err = windows.SetHandleInformation(handle, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
		return err
	}
	si := windows.StartupInfo{Flags: windows.STARTF_USESTDHANDLES, StdOutput: handle, StdErr: handle}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	// Assign the shell before it can spawn descendants.
	if err = windows.CreateProcess(app, line, nil, nil, true, windows.CREATE_SUSPENDED|windows.CREATE_NO_WINDOW, nil, nil, &si, &pi); err != nil {
		return err
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)
	w.Close()
	if err = windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		windows.TerminateProcess(pi.Process, 1)
		return err
	}
	if _, err = windows.ResumeThread(pi.Thread); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { _, err := io.Copy(out, r); done <- err }()
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { windows.TerminateJobObject(job, 1); close(stopped) })
	_, err = windows.WaitForSingleObject(pi.Process, windows.INFINITE)
	if !stop() {
		<-stopped
	}
	windows.TerminateJobObject(job, 1)
	readErr := <-done
	if err != nil {
		return err
	}
	if readErr != nil {
		return readErr
	}
	var code uint32
	if err = windows.GetExitCodeProcess(pi.Process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("exit status %d", code)
	}
	return nil
}
