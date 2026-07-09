//go:build windows

package librespot

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// dlopen obtains a module handle via LoadLibraryEx; purego.RegisterLibFunc
// resolves symbols from it with GetProcAddress. Windows import resolution
// is always eager, matching the unix RTLD_NOW intent. The modern search
// flags resolve dependent DLLs from the cdylib's own directory and the
// default system set only — never CWD or PATH, which the legacy altered
// search order would fall through to (bead aria.fm-hj7). DLL_LOAD_DIR
// requires the absolute path Locate always yields.
func dlopen(path string) (uintptr, error) {
	h, err := windows.LoadLibraryEx(path, 0,
		windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_DEFAULT_DIRS)
	if err != nil {
		return 0, fmt.Errorf("librespot: LoadLibraryEx %s: %w", path, err)
	}
	return uintptr(h), nil
}
