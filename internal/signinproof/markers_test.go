package signinproof

import (
	"os"
	"strings"
	"testing"
)

// Every marker the rig greps aria.log for must be a log line app/session.go
// actually writes. The provider migration (4262c41) folded the two per-grant
// lines into one, and nothing noticed until the rig was rebuilt for the
// native app (aria.fm-i24e.9): a run would have failed D1 on a good sign-in.
func TestMarkersAreLoggedBySession(t *testing.T) {
	src, err := os.ReadFile("../../app/session.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{MarkerWebAPIGrant, MarkerSessionGrant, MarkerConsentOnRestart} {
		if !strings.Contains(string(src), `sessionLog.Info("`+m+`")`) {
			t.Errorf("app/session.go logs no %q", m)
		}
	}
}

// scripts/signin-proof-run.sh greps the log with its own copy of the
// markers (M_WEBAPI, M_SESSION, M_CONSENT). A copy left behind when the
// constants moved failed D1 on a good sign-in in the first native run
// (aria.fm-i24e.9), so the copy is held to the constants too.
func TestRunScriptMarkersMatch(t *testing.T) {
	src, err := os.ReadFile("../../scripts/signin-proof-run.sh")
	if err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]string{
		"M_WEBAPI":  MarkerWebAPIGrant,
		"M_SESSION": MarkerSessionGrant,
		"M_CONSENT": MarkerConsentOnRestart,
	} {
		if !strings.Contains(string(src), "\n"+name+"='"+m+"'\n") {
			t.Errorf("signin-proof-run.sh: %s is not '%s'", name, m)
		}
	}
}
