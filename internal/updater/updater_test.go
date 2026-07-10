package updater

import "testing"

func TestValidateAssetURL(t *testing.T) {
	cases := []struct {
		name string
		url  string
		ok   bool
	}{
		{"real release download", "https://gitlab.com/cmdly/aria.fm/-/releases/v0.5.4/downloads/aria-linux", true},
		{"real installer asset", "https://gitlab.com/cmdly/aria.fm/-/releases/v0.5.4/downloads/aria-fm-setup-v0.5.4.exe", true},
		{"http scheme rejected", "http://gitlab.com/cmdly/aria.fm/-/releases/v0.5.4/downloads/aria-linux", false},
		{"attacker host rejected", "https://evil.example/malware", false},
		{"attacker gitlab project rejected", "https://gitlab.com/attacker/evil/-/releases/v1/downloads/mal", false},
		{"gitlab host but foreign path rejected", "https://gitlab.com/cmdly/other-repo/-/releases/v1/downloads/x", false},
		{"empty url rejected", "", false},
		{"scheme-relative / no host rejected", "//gitlab.com/cmdly/aria.fm/x", false},
		{"path-traversal escaping project prefix rejected", "https://gitlab.com/cmdly/aria.fm/../attacker/x", false},
		{"raw generic-registry api url rejected", "https://gitlab.com/api/v4/projects/123/packages/generic/aria/v0.5.4/aria-fm-setup-v0.5.4.exe", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateAssetURL(c.url)
			if c.ok && err != nil {
				t.Errorf("validateAssetURL(%q) = %v, want nil", c.url, err)
			}
			if !c.ok && err == nil {
				t.Errorf("validateAssetURL(%q) = nil, want error", c.url)
			}
		})
	}
}
