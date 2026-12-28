package monitor_test

import (
	"math"
	"mokapi/runtime/monitor"
	"runtime/debug"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func TestReadGoMemory(t *testing.T) {
	t.Run("heap and system", func(t *testing.T) {
		m := monitor.ReadGoMemory()

		require.Positive(t, m.Heap)
		require.GreaterOrEqual(t, m.System, m.Heap)
	})

	t.Run("GOMEMLIMIT is not set", func(t *testing.T) {
		old := debug.SetMemoryLimit(math.MaxInt64)
		defer debug.SetMemoryLimit(old)

		require.Zero(t, monitor.ReadGoMemory().MemoryLimit)
	})

	t.Run("GOMEMLIMIT is set", func(t *testing.T) {
		old := debug.SetMemoryLimit(400 << 20)
		defer debug.SetMemoryLimit(old)

		require.Equal(t, int64(400<<20), monitor.ReadGoMemory().MemoryLimit)
	})
}

func file(content string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(content)}
}

func TestReadContainerMemory(t *testing.T) {
	const v2 = "sys/fs/cgroup/"
	const v1 = "sys/fs/cgroup/memory/"

	testcases := []struct {
		name     string
		files    fstest.MapFS
		expected *monitor.ContainerMemory
	}{
		{
			name: "v2 with limit",
			files: fstest.MapFS{
				v2 + "memory.current": file("164000000\n"),
				v2 + "memory.max":     file("536870912\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 164000000, Limit: 536870912},
		},
		{
			name: "v2 subtracts the inactive file cache",
			files: fstest.MapFS{
				v2 + "memory.current": file("164000000\n"),
				v2 + "memory.max":     file("536870912\n"),
				v2 + "memory.stat":    file("anon 1\nfile 2\ninactive_file 64000000\nactive_file 5\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 100000000, Limit: 536870912},
		},
		{
			name: "v2 inactive file larger than usage",
			files: fstest.MapFS{
				v2 + "memory.current": file("10\n"),
				v2 + "memory.stat":    file("inactive_file 20\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 0},
		},
		{
			name: "v2 without memory.stat",
			files: fstest.MapFS{
				v2 + "memory.current": file("100\n"),
				v2 + "memory.max":     file("200\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 100, Limit: 200},
		},
		{
			name: "v2 invalid inactive_file",
			files: fstest.MapFS{
				v2 + "memory.current": file("100\n"),
				v2 + "memory.stat":    file("inactive_file x\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 100},
		},
		{
			name: "v2 memory.stat without inactive_file",
			files: fstest.MapFS{
				v2 + "memory.current": file("100\n"),
				v2 + "memory.stat":    file("anon 1\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 100},
		},
		{
			name: "v2 max means no limit",
			files: fstest.MapFS{
				v2 + "memory.current": file("100\n"),
				v2 + "memory.max":     file("max\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 100},
		},
		{
			name: "v2 invalid limit",
			files: fstest.MapFS{
				v2 + "memory.current": file("100\n"),
				v2 + "memory.max":     file("lots\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 100},
		},
		{
			name: "v2 invalid usage",
			files: fstest.MapFS{
				v2 + "memory.current": file("lots\n"),
				v2 + "memory.max":     file("200\n"),
			},
		},
		{
			name: "v1 with limit",
			files: fstest.MapFS{
				v1 + "memory.usage_in_bytes": file("164000000\n"),
				v1 + "memory.limit_in_bytes": file("536870912\n"),
				v1 + "memory.stat":           file("cache 1\ntotal_inactive_file 64000000\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 100000000, Limit: 536870912},
		},
		{
			name: "v1 without limit on a host describes the machine",
			files: fstest.MapFS{
				v1 + "memory.usage_in_bytes": file("164000000\n"),
				v1 + "memory.limit_in_bytes": file("9223372036854771712\n"),
				"proc/self/mountinfo":        file("30 25 0:26 / /sys/fs/cgroup/memory rw,nosuid - cgroup cgroup rw,memory\n"),
			},
		},
		{
			name: "v1 without limit in a container mount",
			files: fstest.MapFS{
				v1 + "memory.usage_in_bytes": file("164000000\n"),
				v1 + "memory.limit_in_bytes": file("9223372036854771712\n"),
				"proc/self/mountinfo":        file("30 25 0:26 /docker/abc /sys/fs/cgroup/memory ro,nosuid - cgroup cgroup ro,memory\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 164000000},
		},
		{
			name: "v1 without limit and without mountinfo",
			files: fstest.MapFS{
				v1 + "memory.usage_in_bytes": file("164000000\n"),
				v1 + "memory.limit_in_bytes": file("9223372036854771712\n"),
			},
		},
		{
			name: "v1 mountinfo of other controllers does not count",
			files: fstest.MapFS{
				v1 + "memory.usage_in_bytes": file("164000000\n"),
				v1 + "memory.limit_in_bytes": file("9223372036854771712\n"),
				"proc/self/mountinfo":        file("30 25 0:26 /docker/abc /sys/fs/cgroup/cpu ro - cgroup cgroup ro,cpu\nbroken line\n"),
			},
		},
		{
			name: "v1 invalid usage",
			files: fstest.MapFS{
				v1 + "memory.usage_in_bytes": file("x\n"),
				v1 + "memory.limit_in_bytes": file("200\n"),
			},
		},
		{
			name: "v1 invalid limit counts as no limit",
			files: fstest.MapFS{
				v1 + "memory.usage_in_bytes": file("100\n"),
				v1 + "memory.limit_in_bytes": file("x\n"),
			},
		},
		{
			name:  "no cgroup",
			files: fstest.MapFS{},
		},
		{
			name: "v2 wins over v1",
			files: fstest.MapFS{
				v2 + "memory.current":        file("100\n"),
				v1 + "memory.usage_in_bytes": file("999\n"),
			},
			expected: &monitor.ContainerMemory{Usage: 100},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, monitor.ReadContainerMemory(tc.files))
		})
	}
}
