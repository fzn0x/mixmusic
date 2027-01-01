package main

// The sitemap with the translated pages of each language, the landing page
// and the Themes pages: Zola's lists the site's pages, which the languages'
// pages, made after it, are not; each copy of a page names the others as its
// alternates, as search engines read them.

import (
	"encoding/xml"
	"fmt"
	"strings"
)

type sitemapURL struct {
	Loc     string `xml:"loc"`
	Lastmod string `xml:"lastmod,omitempty"`
}

type urlset struct {
	URLs []sitemapURL `xml:"url"`
}

// sitemap returns Zola's sitemap src with the pages at paths in each
// language, at canonical, and the alternates of each.
func sitemap(src []byte, canonical string, paths []string) ([]byte, error) {
	var set urlset
	if err := xml.Unmarshal(src, &set); err != nil {
		return nil, fmt.Errorf("sitemap.xml: %w", err)
	}
	canonical = strings.TrimRight(canonical, "/") + "/"
	// The path of each copy of a translated page.
	home := map[string]string{}
	for _, path := range paths {
		for _, l := range languages {
			home[canonical+l.path()+path] = path
		}
	}
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">` + "\n")
	write := func(u sitemapURL) {
		b.WriteString("  <url>\n    <loc>")
		xml.EscapeText(&b, []byte(u.Loc))
		b.WriteString("</loc>\n")
		if u.Lastmod != "" {
			b.WriteString("    <lastmod>")
			xml.EscapeText(&b, []byte(u.Lastmod))
			b.WriteString("</lastmod>\n")
		}
		if path, ok := home[u.Loc]; ok {
			for _, l := range languages {
				fmt.Fprintf(&b, "    <xhtml:link rel=\"alternate\" hreflang=\"%s\" href=\"%s\" />\n", l.Tag, canonical+l.path()+path)
			}
			fmt.Fprintf(&b, "    <xhtml:link rel=\"alternate\" hreflang=\"x-default\" href=\"%s\" />\n", canonical+path)
		}
		b.WriteString("  </url>\n")
	}
	listed := map[string]bool{}
	for _, u := range set.URLs {
		u.Loc = strings.TrimSpace(u.Loc)
		if listed[u.Loc] {
			continue
		}
		listed[u.Loc] = true
		write(u)
	}
	for _, path := range paths {
		for _, l := range languages {
			if loc := canonical + l.path() + path; !listed[loc] {
				listed[loc] = true
				write(sitemapURL{Loc: loc})
			}
		}
	}
	b.WriteString("</urlset>\n")
	return []byte(b.String()), nil
}
