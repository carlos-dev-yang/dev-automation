package process

import (
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
)

type processIdentity struct {
	PID, GroupID int
	Birth        string
	Zombie       bool
}

func identity(pid int) (processIdentity, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		// Darwin's KinfoProc wrapper returns EIO when a reaped PID yields a zero-length record.
		// Confirm absence independently; an existing but unreadable PID remains unknown.
		if errors.Is(err, unix.EIO) && errors.Is(unix.Kill(pid, 0), unix.ESRCH) {
			return processIdentity{}, unix.ESRCH
		}
		return processIdentity{}, err
	}
	if info.Proc.P_pid == 0 {
		return processIdentity{}, unix.ESRCH
	}
	return processIdentity{PID: int(info.Proc.P_pid), GroupID: int(info.Eproc.Pgid), Birth: fmt.Sprintf("%d:%d", info.Proc.P_starttime.Sec, info.Proc.P_starttime.Usec), Zombie: info.Proc.P_stat == 5}, nil // SZOMB from sys/proc.h.
}
func groupMembers(group int) ([]processIdentity, error) {
	all, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	result := []processIdentity{}
	for _, info := range all {
		if int(info.Eproc.Pgid) != group || info.Proc.P_stat == 5 {
			continue
		}
		result = append(result, processIdentity{PID: int(info.Proc.P_pid), GroupID: group, Birth: fmt.Sprintf("%d:%d", info.Proc.P_starttime.Sec, info.Proc.P_starttime.Usec)})
	}
	return result, nil
}
func absent(err error) bool { return errors.Is(err, unix.ESRCH) }
