package monitor

import (
	"bufio"
	"bytes"
	"io/fs"
	"math"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
)

// GoMemory is the memory of the Go runtime. A field of 0 is not set (MemoryLimit).
type GoMemory struct {
	// Heap is the same number as the memory usage in the overview, HeapAlloc
	Heap uint64 `json:"heap"`
	// System is the memory taken from the operating system and not given back yet
	System uint64 `json:"system"`
	// MemoryLimit is GOMEMLIMIT, left out if it is not set
	MemoryLimit int64 `json:"memoryLimit,omitempty"`
}

func ReadGoMemory() GoMemory {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)

	m := GoMemory{Heap: stats.HeapAlloc, System: stats.Sys - stats.HeapReleased}
	// a negative input only reads the limit, math.MaxInt64 means that it is not set
	if limit := debug.SetMemoryLimit(-1); limit != math.MaxInt64 {
		m.MemoryLimit = limit
	}
	return m
}

// ContainerMemory is the memory of the cgroup Mokapi runs in. Limit is left out if there is none.
type ContainerMemory struct {
	Usage uint64 `json:"usage"`
	Limit uint64 `json:"limit,omitempty"`
}

// noLimitV1 and above: cgroup v1 reports a limit of about 2^63 for no limit, rounded to a page.
const noLimitV1 = 1 << 62

// ReadContainerMemory reads the memory of the cgroup from fsys, which is the root of the file
// system (os.DirFS("/")). It returns nil if there is no cgroup, a file can't be read or the values
// don't describe a container. The file cache is not part of the usage, as for `kubectl top`:
// without it the search index would cause a warning for memory that the kernel gives back.
func ReadContainerMemory(fsys fs.FS) *ContainerMemory {
	if m := readCgroupV2(fsys); m != nil {
		return m
	}
	return readCgroupV1(fsys)
}

func readCgroupV2(fsys fs.FS) *ContainerMemory {
	const dir = "sys/fs/cgroup/"
	current, ok := readNumber(fsys, dir+"memory.current")
	if !ok {
		return nil
	}
	m := &ContainerMemory{Usage: withoutFileCache(current, fsys, dir+"memory.stat", "inactive_file")}
	// "max" is not a number: no limit
	if limit, ok := readNumber(fsys, dir+"memory.max"); ok {
		m.Limit = limit
	}
	return m
}

// readCgroupV1 reads the limit of the cgroup. On a host the files describe the whole machine, so
// they only count with a real limit, or if the cgroup is mounted from the container's own path.
func readCgroupV1(fsys fs.FS) *ContainerMemory {
	const dir = "sys/fs/cgroup/memory/"
	usage, ok := readNumber(fsys, dir+"memory.usage_in_bytes")
	if !ok {
		return nil
	}
	m := &ContainerMemory{Usage: withoutFileCache(usage, fsys, dir+"memory.stat", "total_inactive_file")}
	if limit, ok := readNumber(fsys, dir+"memory.limit_in_bytes"); ok && limit < noLimitV1 {
		m.Limit = limit
		return m
	}
	if inContainerMount(fsys) {
		return m
	}
	return nil
}

// inContainerMount reports whether the memory cgroup is mounted from a path other than the root of
// the hierarchy. A container shows its own cgroup there, the host shows "/".
func inContainerMount(fsys fs.FS) bool {
	data, err := fs.ReadFile(fsys, "proc/self/mountinfo")
	if err != nil {
		return false
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		// id parent major:minor root mount-point options [optional fields] - fstype source super-options
		fields := strings.Fields(scanner.Text())
		separator := slices.Index(fields, "-")
		if len(fields) < 6 || separator < 0 || len(fields) < separator+4 {
			continue
		}
		isMemoryCgroup := fields[separator+1] == "cgroup" && strings.Contains(fields[separator+3], "memory")
		if isMemoryCgroup && fields[3] != "/" {
			return true
		}
	}
	return false
}

// withoutFileCache subtracts the inactive file cache named by key, if memory.stat has it.
func withoutFileCache(usage uint64, fsys fs.FS, statFile, key string) uint64 {
	data, err := fs.ReadFile(fsys, statFile)
	if err != nil {
		return usage
	}
	for _, line := range strings.Split(string(data), "\n") {
		name, value, found := strings.Cut(line, " ")
		if !found || name != key {
			continue
		}
		cache, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return usage
		}
		return usage - min(cache, usage)
	}
	return usage
}

func readNumber(fsys fs.FS, name string) (uint64, bool) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	return n, err == nil
}
