package main

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func runningProcesses() ([]processEntry, error) {
	output, err := exec.Command("/bin/ps", "-axww", "-o", "pid=,comm=").Output()
	if err != nil {
		return nil, err
	}
	var result []processEntry
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		i := strings.IndexAny(line, " \t")
		if i < 1 {
			continue
		}
		pid, err := strconv.Atoi(line[:i])
		name := strings.TrimSpace(line[i:])
		if err == nil && pid > 0 && name != "" {
			result = append(result, processEntry{filepath.Base(name), pid})
		}
	}
	return result, nil
}
