// Package theme is aria.fm's color system: the design tokens a window is
// drawn with (Tokens, AriaTokens), the built-in catalog, deriving a full
// palette from a theme document's few anchors, and validating a document
// and its contrast (aria.fm-supe.8.1). It draws nothing and knows nothing
// of the window: the shell picks a theme (themepref.go) and reads its
// tokens.
package theme
