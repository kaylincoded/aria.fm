package updater

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
)

// When the process can't tell which file it runs from (os.Executable fails:
// no /proc, say) there is nothing it could replace. The check still offered
// whatever the release declared for the install it guessed, and applying
// failed with "updater: locate executable: …" as the toast's text
// (aria.fm-i24e.33). The answer and the message agree now: the check says
// this install can't update itself, and so does the apply, in words.

var errNoProc = errors.New("readlink /proc/self/exe: no such file or directory")

func TestAnInstallThatCannotFindItselfIsNotOfferedAnUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("on Windows the installer replaces the install; nothing is located")
	}
	runAs(t, "", errNoProc, "", "")
	// A release that declares an applyable artifact for exactly what this
	// install reads as, so only not knowing the executable stands between
	// it and an offer.
	kind := installKind()
	srv, key := releaseServer(t, "v9.9.9", []string{"aria-fm-v9.9.9-self"},
		func(base string) manifest {
			return manifest{Schema: manifestSchema, Tag: "v9.9.9", Artifacts: []manifestArtifact{{
				Name: "aria-fm-v9.9.9-self", OS: runtime.GOOS, Arch: runtime.GOARCH,
				Kind: kind, Applyable: true, URL: base + "aria-fm-v9.9.9-self",
			}}}
		})
	defer swapKeyAndURLChecks(t, key, srv)()
	defer swapProjectAPI(t, srv.URL)()

	info, err := CheckForUpdate(context.Background(), "v0.1.0", ChannelStable)
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if info.DownloadURL != "" {
		t.Errorf("offered %q to an install that can't locate itself", info.DownloadURL)
	}
	assertNoAsset(t, info, "v9.9.9")

	// With the executable known, the same release is an offer: the fixture
	// is what the check would act on.
	executable = func() (string, error) { return "/home/u/aria-fm/aria-fm", nil }
	if info, err := CheckForUpdate(context.Background(), "v0.1.0", ChannelStable); err != nil || !info.Available {
		t.Fatalf("with the executable known: info %+v, err %v; want the update offered", info, err)
	}
}

func TestApplySaysWhyAnInstallThatCannotFindItselfIsNotUpdated(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("on Windows the installer replaces the install; nothing is located")
	}
	fetched := 0
	url := countingUpdateServer(t, []byte("aria.fm 9.9.9"), &fetched)
	runAs(t, "", errNoProc, "", "")

	_, err := DownloadAndApply(context.Background(), url)
	var unknown *UnknownExecutableError
	if !errors.As(err, &unknown) || !errors.Is(err, errNoProc) {
		t.Fatalf("DownloadAndApply failed with %v, want an UnknownExecutableError carrying %v", err, errNoProc)
	}
	for _, want := range []string{"aria.fm", "can't update itself", errNoProc.Error()} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not say %q", err, want)
		}
	}
	if strings.HasPrefix(err.Error(), "updater:") {
		t.Errorf("the refusal is what the toast shows and begins as a log line: %q", err)
	}
	if fetched != 0 {
		t.Errorf("%d requests were made for an update that can't be applied", fetched)
	}
}
