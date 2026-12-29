package types

import (
	"encoding/json"
	"testing"
)

func TestADescriptionKeepsItsLines(t *testing.T) {
	for name, c := range map[string]struct{ html, want string }{
		"a line each":   {`<p>A series. <a href="https://a.example">https://a.example</a></p><p><br /></p><p>0:00 One</p><p>8:10 Two &amp; three</p><p>&nbsp;</p><p><br></p><p>End</p>`, "A series. https://a.example\n\n0:00 One\n8:10 Two & three\n\nEnd"},
		"paragraphs":    {"<p>One\n  long.</p>\n<p>Two.<br/>Three.</p>", "One long.\n\nTwo.\nThree."},
		"named links":   {`<p>Get <a rel="x" href='https://a.example/?a=1&amp;b=2'>the shirt</a> now, <a href="mailto:a@b.example">write</a></p>`, "Get the shirt https://a.example/?a=1&b=2 now, write"},
		"a list":        {`<p>Sponsors</p><ul><li>One</li><li>Two</li></ul><p>x &lt; y</p>`, "Sponsors\n\n• One\n• Two\n\nx < y"},
		"no HTML in it": {"Just words", "Just words"},
		"nothing":       {"<p> </p>", "flat"},
	} {
		b, err := json.Marshal(map[string]any{"id": "e", "name": "E", "uri": EpisodeURI + "e", "description": "flat", "html_description": c.html, "show": map[string]any{"id": "s"}})
		if err != nil {
			t.Fatal(err)
		}
		var e Episode
		var s Show
		if err := json.Unmarshal(b, &e); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		if e.Description != c.want || s.Description != c.want || e.Name != "E" || e.Show == nil {
			t.Errorf("%s: episode %q, podcast %q; want %q", name, e.Description, s.Description, c.want)
		}
	}
	// Without the HTML, as in what the app itself has stored.
	var e Episode
	if err := json.Unmarshal([]byte(`{"description":"a\nb"}`), &e); err != nil || e.Description != "a\nb" {
		t.Errorf("plain: %q, %v", e.Description, err)
	}
}
