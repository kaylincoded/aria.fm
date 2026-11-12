// Package repocheck holds tests over the files a release ships or a reader
// trusts that no Go package compiles: the AppStream metadata, the packaging
// scripts, the CI gates and the docs. A statement in one of them that stopped
// being true (the metainfo describing an Electron app, a header naming a
// generator that was deleted) fails here instead of reaching a user
// (aria.fm-i24e.19.46, aria.fm-i24e.19.52).
package repocheck
