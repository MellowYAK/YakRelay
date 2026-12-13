//go:build windows && amd64

package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"unsafe"
)

func systemTool(parts ...string) string {
	return filepath.Join(append([]string{os.Getenv("WINDIR"), "System32"}, parts...)...)
}
func verifyTransportFiles(ctx context.Context, c transportConfig) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	checker := filepath.Join(filepath.Dir(exe), "start-ssh-pilot.ps1")
	u := c.Base[8:]
	cmd := exec.CommandContext(ctx, systemTool("WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-File", checker, "-Server", u, "-DeviceAccount", c.approval.SSHAccount, "-RelayPort", strconv.Itoa(c.approval.RelayPort), "-AdapterPort", strconv.Itoa(c.AdapterPort), "-IdentityFile", c.file("device"), "-KnownHostsFile", c.file("known_hosts"), "-PrivateDirectory", c.dir, "-CheckConfig")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if e = cmd.Run(); e != nil {
		return fmt.Errorf("Official SSH configuration or private file check failed")
	}
	return nil
}
func sshArgs(c transportConfig) []string {
	return []string{"-F", "none", "-N", "-T", "-p", "22", "-i", filepath.ToSlash(c.file("device")), "-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none", "-o", "PasswordAuthentication=no", "-o", "KbdInteractiveAuthentication=no", "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile=\"" + filepath.ToSlash(c.file("known_hosts")) + "\"", "-o", "GlobalKnownHostsFile=none", "-o", "UpdateHostKeys=no", "-o", "ExitOnForwardFailure=yes", "-o", "ServerAliveInterval=20", "-o", "ServerAliveCountMax=3", "-o", "ConnectTimeout=10", "-o", "ForwardAgent=no", "-o", "ForwardX11=no", "-o", "ControlMaster=no", "-o", "ProxyCommand=none", "-o", "ProxyJump=none", "-R", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", c.approval.RelayPort, c.AdapterPort), c.approval.SSHAccount + "@" + c.Base[8:]}
}

// Use normal visible console semantics; previous hidden/captured SSH runs were
// not accepted. A kill-on-close Job owns only the subprocess created here.
var kernel = syscall.NewLazyDLL("kernel32.dll")
var createJob = kernel.NewProc("CreateJobObjectW")
var setJob = kernel.NewProc("SetInformationJobObject")
var assignJob = kernel.NewProc("AssignProcessToJobObject")

type jobBasic struct {
	PerProcess, PerJob   int64
	Flags                uint32
	MinWS, MaxWS         uintptr
	Active               uint32
	Affinity             uintptr
	Priority, Scheduling uint32
}
type jobExtended struct {
	Basic                                          jobBasic
	IO                                             [6]uint64
	ProcessMemory, JobMemory, PeakProcess, PeakJob uintptr
}

func startSSH(ctx context.Context, c transportConfig) (*exec.Cmd, func(), error) {
	return startOwnedProcess(ctx, systemTool("OpenSSH", "ssh.exe"), sshArgs(c))
}
func startOwnedProcess(ctx context.Context, path string, args []string) (*exec.Cmd, func(), error) {
	h, _, _ := createJob.Call(0, 0)
	if h == 0 {
		return nil, nil, fmt.Errorf("owned process containment unavailable")
	}
	closeJob := func() { syscall.CloseHandle(syscall.Handle(h)) }
	info := jobExtended{}
	info.Basic.Flags = 0x2000
	ok, _, _ := setJob.Call(h, 9, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if ok == 0 {
		closeJob()
		return nil, nil, fmt.Errorf("owned process containment unavailable")
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x10}
	if e := cmd.Start(); e != nil {
		closeJob()
		return nil, nil, e
	}
	p, e := syscall.OpenProcess(0x0101, false, uint32(cmd.Process.Pid))
	if e != nil {
		cmd.Process.Kill()
		cmd.Wait()
		closeJob()
		return nil, nil, fmt.Errorf("cannot contain owned SSH process")
	}
	ok, _, _ = assignJob.Call(h, uintptr(p))
	syscall.CloseHandle(p)
	if ok == 0 {
		cmd.Process.Kill()
		cmd.Wait()
		closeJob()
		return nil, nil, fmt.Errorf("cannot contain owned SSH process")
	}
	return cmd, closeJob, nil
}
