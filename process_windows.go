package main

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

// The non-inheritable job handle lives for the lifetime of the server.
// When Windows closes it at process exit, the SSH tunnel closes as well.
func bindChildren() error {
	j, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return e
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, e = windows.SetInformationJobObject(j, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); e != nil {
		windows.CloseHandle(j)
		return e
	}
	if e = windows.AssignProcessToJobObject(j, windows.CurrentProcess()); e != nil {
		windows.CloseHandle(j)
		return e
	}
	return nil
}
