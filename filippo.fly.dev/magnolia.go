package main

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/feeds"
)

// magnoliaNewsletter is the username of the Magnolia newsletter on Buttondown.
const magnoliaNewsletter = "magnolia-ca"

const magnoliaDescription = "Magnolia is a free post-quantum certification authority, operated in Europe."

// magnoliaImage is the default social media image of the Magnolia pages.
const magnoliaImage = "https://magnolia-ca.eu/images/magnolia_card.png"

// magnoliaPosts are the posts of blog.magnolia-ca.eu, newest first.
//
// A no-break space (U+00A0) or a word joiner (U+2060) in a subject keeps the
// heading from wrapping there. Page titles and feed titles don't have them.
//
// The blog is static. Each post has the fields that the Buttondown API returns
// for an email, and its body is magnolia/<slug>.md, in Buttondown's Markdown
// dialect. A post can be imported into a Buttondown newsletter as it is. The
// imported email needs the ID of the post as its override_guid metadata field,
// because the ID is the GUID of the feed item.
var magnoliaPosts = []*buttondownEmail{
	{
		ID:          "87b1fbf0-b730-4c11-bd07-dc793286d5a3",
		Slug:        "hello",
		Subject:     "Magnolia, a free post-\u2060quantum\u00a0CA operated in Europe",
		Description: "Announcing Magnolia, a new public post-quantum certification authority, operated from Europe by Geomys.",
		PublishDate: "2026-12-17T19:30:00Z",
		Image:       "https://blog.magnolia-ca.eu/images/magnolia_hello.png",
	},
}

//go:embed magnolia/*.md
var magnoliaBodies embed.FS

//go:embed magnolia.html.tmpl
var magnoliaTemplate string

var magnoliaTmpl = template.Must(template.New("magnolia").Funcs(funcs).Parse(magnoliaTemplate))

type magnoliaPage struct {
	Title       string
	Description string
	URL         string
	Image       string
	Newsletter  string
	Post        *buttondownEmail   // only on post pages
	Body        template.HTML      // only on post pages, the body with its subscribe boxes
	Posts       []*buttondownEmail // only on the blog index
	Latest      *buttondownEmail   // only on the home page, nil if there are no posts
}

func magnolia(mux *http.ServeMux) {
	var posts []*buttondownEmail
	for _, p := range magnoliaPosts {
		md, err := magnoliaBodies.ReadFile("magnolia/" + p.Slug + ".md")
		if err != nil {
			log.Fatalf("failed to read Magnolia post: %v", err)
		}
		p.Body, err = magnoliaBody(string(md))
		if err != nil {
			log.Printf("hiding Magnolia post %q: %v", p.Slug, err)
			continue
		}
		posts = append(posts, p)
	}
	magnoliaRoutes(mux, posts)
	magnoliaRepository(mux)
}

// magnoliaDisclosures is the disclosures manifest required by Section 2.1.1 of
// the Chrome Quantum-resistant Root Program policy.
//
//go:embed magnolia_disclosures.json
var magnoliaDisclosures []byte

// magnoliaMirror66252_100 is the public key of the mirroring cosigner 66252.100.
//
//go:embed magnolia_mirror_66252.100.pem
var magnoliaMirror66252_100 []byte

// magnoliaRepository serves the public Repository of the CA.
func magnoliaRepository(mux *http.ServeMux) {
	mux.Handle("repo.magnolia-ca.eu/{$}", HTMLHandler("magnolia_repo.html"))
	mux.Handle("repo.magnolia-ca.eu/images/", StaticHandler())
	mux.Handle("repo.magnolia-ca.eu/favicon.ico", http.RedirectHandler("/images/magnolia_favicon.ico", http.StatusFound))
	mux.Handle("repo.magnolia-ca.eu/ownership", HTMLHandler("magnolia_ownership.html"))
	mux.HandleFunc("repo.magnolia-ca.eu/mtc-disclosures.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write(magnoliaDisclosures)
	})
	mux.HandleFunc("repo.magnolia-ca.eu/mirror-66252.100.pem", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=UTF-8")
		w.Write(magnoliaMirror66252_100)
	})
}

// magnoliaSubscribeTag is how a paragraph with only Buttondown's
// {{ subscribe_form }} template tag renders. The post page has a subscribe box
// in its place.
const magnoliaSubscribeTag = "<p>{{ subscribe_form }}</p>"

// magnoliaBody renders the Markdown body of a post. It returns an error if the
// post is an unfinished draft.
func magnoliaBody(md string) (template.HTML, error) {
	if strings.Contains(md, "TKTK") {
		return "", errors.New("draft has a TKTK placeholder")
	}
	body, err := buttondownMarkdown(md)
	if err != nil {
		return "", err
	}
	// Python-Markdown leaves a reference link with no definition as it is.
	if strings.Contains(string(body), "][") {
		return "", errors.New("draft has a reference link with no definition")
	}
	if strings.Count(string(body), "{{") != strings.Count(string(body), magnoliaSubscribeTag) {
		return "", errors.New("draft has an unsupported template tag")
	}
	return body, nil
}

func magnoliaRoutes(mux *http.ServeMux, posts []*buttondownEmail) {
	home := magnoliaPage{
		Title:       "Magnolia",
		Description: magnoliaDescription,
		URL:         "https://magnolia-ca.eu/",
		Image:       magnoliaImage,
		Newsletter:  magnoliaNewsletter,
	}
	if len(posts) > 0 {
		home.Latest = posts[0]
	}
	mux.Handle("magnolia-ca.eu/{$}", magnoliaHandler("home", home))
	mux.Handle("magnolia-ca.eu/images/", StaticHandler())
	mux.Handle("magnolia-ca.eu/favicon.ico", http.RedirectHandler("/images/magnolia_favicon.ico", http.StatusFound))
	mux.Handle("www.magnolia-ca.eu/", HostRedirectHandler("magnolia-ca.eu", http.StatusMovedPermanently))

	mux.Handle("blog.magnolia-ca.eu/{$}", magnoliaHandler("index", magnoliaPage{
		Title:       "Magnolia Blog",
		Description: magnoliaDescription,
		URL:         "https://blog.magnolia-ca.eu/",
		Image:       magnoliaImage,
		Newsletter:  magnoliaNewsletter,
		Posts:       posts,
	}))
	mux.Handle("blog.magnolia-ca.eu/images/", StaticHandler())
	mux.Handle("blog.magnolia-ca.eu/favicon.ico", http.RedirectHandler("/images/magnolia_favicon.ico", http.StatusFound))
	mux.Handle("blog.magnolia-ca.eu/rss/{$}", magnoliaFeedHandler(posts))
	mux.Handle("blog.magnolia-ca.eu/feed/{$}", http.RedirectHandler("/rss/", http.StatusFound))

	var subscribe strings.Builder
	if err := magnoliaTmpl.ExecuteTemplate(&subscribe, "subscribe", magnoliaNewsletter); err != nil {
		log.Fatalf("failed to render the Magnolia subscribe box: %v", err)
	}

	pages := make(map[string]http.Handler)
	for _, p := range posts {
		page := magnoliaPage{
			Title:       magnoliaPlainTitle(p),
			Description: p.Description,
			URL:         "https://blog.magnolia-ca.eu/" + canonicalSlug(p) + "/",
			Image:       p.Image,
			Newsletter:  magnoliaNewsletter,
			Post:        p,
			Body: template.HTML(strings.ReplaceAll(
				string(p.Body), magnoliaSubscribeTag, subscribe.String())),
		}
		if page.Description == "" {
			page.Description = magnoliaDescription
		}
		if page.Image == "" {
			page.Image = magnoliaImage
		}
		pages[canonicalSlug(p)] = magnoliaHandler("post", page)
	}
	mux.Handle("blog.magnolia-ca.eu/{slug}/{rest...}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, ok := pages[r.PathValue("slug")]
		if !ok || r.PathValue("rest") != "" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		page.ServeHTTP(w, r)
	}))
}

// magnoliaPlainTitle returns the subject of p without no-break spaces and word
// joiners.
func magnoliaPlainTitle(p *buttondownEmail) string {
	return strings.NewReplacer("\u00a0", " ", "\u2060", "").Replace(p.Subject)
}

// magnoliaHandler returns a handler that serves the named template of
// magnolia.html.tmpl, which it executes only once.
func magnoliaHandler(name string, page magnoliaPage) http.Handler {
	var buf bytes.Buffer
	if err := magnoliaTmpl.ExecuteTemplate(&buf, name, page); err != nil {
		log.Fatalf("failed to render Magnolia page %q: %v", page.URL, err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(buf.Bytes())
	})
}

func magnoliaFeedHandler(posts []*buttondownEmail) http.Handler {
	f := &feeds.Feed{
		Title:       "Magnolia",
		Description: magnoliaDescription,
		Link:        &feeds.Link{Href: "https://blog.magnolia-ca.eu/"},
	}
	for _, p := range posts {
		created, err := time.Parse(time.RFC3339, p.PublishDate)
		if err != nil {
			log.Fatalf("failed to parse the date of Magnolia post %q: %v", p.Slug, err)
		}
		f.Items = append(f.Items, &feeds.Item{
			Id:          p.ID,
			IsPermaLink: "false",
			Title:       magnoliaPlainTitle(p),
			Created:     created,
			Link:        &feeds.Link{Href: "https://blog.magnolia-ca.eu/" + canonicalSlug(p) + "/"},
			Author:      &feeds.Author{Name: "Magnolia <hi@magnolia-ca.eu>"},
			Description: p.Description,
			Content:     strings.ReplaceAll(string(p.Body), magnoliaSubscribeTag, ""),
		})
		if len(f.Items) == 10 {
			break
		}
	}
	rss, err := f.ToRss()
	if err != nil {
		log.Fatalf("failed to generate the Magnolia feed: %v", err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		w.Write([]byte(rss))
	})
}
