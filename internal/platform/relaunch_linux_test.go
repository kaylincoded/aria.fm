package platform

import (
	"strconv"
	"syscall"
	"testing"
)

// leakDescriptor opens a descriptor without close-on-exec, as the AppImage
// runtime's keep-alive pipe is, and names it for TestStartProcess's child.
func leakDescriptor(t *testing.T) {
	t.Helper()
	var p [2]int
	if err := syscall.Pipe(p[:]); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(p[0]); _ = syscall.Close(p[1]) })
	t.Setenv("ARIA_TEST_INHERITED_FD", strconv.Itoa(p[1]))
}
