//go:build e2e

package e2e_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/usegavel/gavel/apps/internal/e2ebazel"
)

var (
	bazelRuns = e2ebazel.New(e2ebazel.DefaultLimit)
	diskCache *e2ebazel.DiskCache
)

func TestMain(m *testing.M) {
	os.Exit(runSuite(m))
}

func runSuite(m *testing.M) int {
	cache, err := e2ebazel.NewDiskCache()
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		return 1
	}
	diskCache = cache
	code := m.Run()
	if err := cache.Remove(); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		code = 1
	}
	return code
}
