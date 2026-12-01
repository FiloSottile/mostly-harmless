package main

import (
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/cespare/webtest"
)

func TestMagnolia(t *testing.T) {
	mux := http.NewServeMux()
	magnoliaRoutes(mux, []*buttondownEmail{{
		ID:          "test-guid",
		Slug:        "test-post",
		Subject:     "A test\u00a0po\u2060st",
		Description: "A post for the tests.",
		PublishDate: "2026-12-01T12:00:00Z",
		Image:       "https://blog.magnolia-ca.eu/images/test.png",
		Body:        "<p>Hello, <em>world</em>!</p>\n" + magnoliaSubscribeTag + "\n<p>Goodbye.</p>",
	}})
	webtest.TestHandler(t, "testdata/magnolia.txt", mux)
}

func TestMagnoliaBody(t *testing.T) {
	if _, err := exec.LookPath("markdown_py"); err != nil {
		t.Skip("markdown_py not found")
	}
	body, err := magnoliaBody("A [link][] and [another][l].\n\n[link]: https://example.com/\n[l]: https://example.org/\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `<a href="https://example.com/">link</a>`) {
		t.Errorf("unexpected body: %s", body)
	}
	body, err = magnoliaBody("Hello.\n\n{{ subscribe_form }}\n\nGoodbye.\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), magnoliaSubscribeTag) {
		t.Errorf("unexpected body: %s", body)
	}
	for _, draft := range []string{
		"We have advisors: TKTK\n",
		"Subscribe here: {{ subscribe_form }}\n",
		"Hello, {{ subscriber.name }}.\n",
		"A [link][] with no definition.\n",
		"A [link][l] with no definition.\n",
	} {
		if body, err := magnoliaBody(draft); err == nil {
			t.Errorf("magnoliaBody(%q) = %q, want an error", draft, body)
		}
	}
}
