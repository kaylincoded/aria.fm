package main

import (
	"fmt"
	"log/slog"
	"slices"

	"aria.fm/internal/secretstore"
	"aria.fm/provider/spotify"
	"aria.fm/sdk/host"
	"aria.fm/sdk/manifest"
)

// linkedSigner is the key fingerprint official providers linked into this
// build are bound to: the SHA-256 of aria-fm-release.pub, the key that signs
// aria.fm's own releases. A linked provider has no package signature of its
// own; the build that contains it is what vouches for it, so its id is bound
// to the key that signs the build (aria.fm-hl3n.1, aria.fm-lf48.2).
const linkedSigner = "sha256:477280596d2ec0723fe539f395ada2831bfcf9920d09a01475049a36e5ac3a7d"

// providers is what registerProviders returns: the registry, and the parts
// of linked providers that aria.fm code not yet moved into them still
// reaches directly (aria.fm-lf48). Each such field goes away with its phase.
type providers struct {
	registry *host.Registry
	spotify  *spotify.Provider
	spotifyH *host.Provider
}

// declaredDomains is every network domain the registered providers declare,
// once each: the hosts the image proxy may fetch and the CSP may load.
func (p *providers) declaredDomains() []string {
	var out []string
	for _, prov := range p.registry.All() {
		for _, d := range prov.Manifest.GetNetworkDomains() {
			if !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	return out
}

// registerProviders registers every official provider linked into this
// build, in one explicit list (plan D7). Adding or removing one is a
// one-line, greppable diff here.
func registerProviders(log *slog.Logger) (*providers, error) {
	official := map[string]string{spotify.ID: linkedSigner}
	// Bindings aren't persisted yet: every provider today is linked and
	// seeded here. Persisting All() arrives with installed providers.
	bindings, _, err := manifest.NewBindings(official, nil)
	if err != nil {
		return nil, err
	}
	// Keyring when this session has one, file store when it does not. FreeBSD
	// and minimal WM sessions have no Secret Service, and provider secrets
	// must survive a restart there too.
	secrets, err := secretstore.Default()
	if err != nil {
		return nil, err
	}
	registry, err := host.NewRegistry(host.Config{Bindings: bindings, Secrets: secrets, Log: log})
	if err != nil {
		return nil, err
	}
	out := &providers{registry: registry}

	reg := spotify.Registration(linkedSigner)
	newSpotify := reg.New
	reg.New = func(svc host.Services) (any, error) {
		v, err := newSpotify(svc)
		out.spotify, _ = v.(*spotify.Provider)
		return v, err
	}
	if out.spotifyH, err = registry.Register(reg); err != nil {
		return nil, fmt.Errorf("register %s: %w", spotify.ID, err)
	}
	return out, nil
}
