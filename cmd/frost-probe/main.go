// frost-probe writes the image proxy's frost rendition of a local image
// (aria.fm-zdr6) so the blur can be eyeballed or fed to a headless check
// without a running backend:
//
//	go run ./cmd/frost-probe hero.jpg frost.jpg
package main

import (
	"fmt"
	"os"

	"aria.fm/internal/imgproxy"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: frost-probe <in.jpg|png> <out.jpg>")
		os.Exit(2)
	}
	in, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out, err := imgproxy.FrostRendition(in)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(os.Args[2], out, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
