package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"unsafe"
)

func runningProcesses() ([]processEntry, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var result []processEntry
	err = windows.Process32First(snapshot, &entry)
	for err == nil {
		if entry.ProcessID > 0 {
			result = append(result, processEntry{windows.UTF16ToString(entry.ExeFile[:]), int(entry.ProcessID)})
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return result, nil
}
