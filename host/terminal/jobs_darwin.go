package terminal

import "golang.org/x/sys/unix"

// Query only the shell's controlling tty. Some zsh prompts keep long-lived
// workers on separate PTYs; those aren't jobs of this terminal. Avoid spawning
// setuid ps on each idle check (it cannot run under sandbox-exec).
func nativeJobs(pid int) (busy, ok bool) {
	shell, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || shell.Eproc.Tdev == -1 {
		return false, false
	}
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.tty", int(shell.Eproc.Tdev))
	if err != nil {
		return false, false
	}
	const zombie = 5 // SZOMB in sys/proc.h
	for _, p := range procs {
		if int(p.Eproc.Ppid) == pid && int(p.Eproc.Pgid) != pid && p.Proc.P_stat != zombie {
			return true, true
		}
	}
	return false, true
}
