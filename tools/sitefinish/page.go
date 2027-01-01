package main

// Each language's pages, made from the English ones Zola built (the landing
// page and the Themes pages, at their paths under the root): their words
// translated, their lang (and dir, read right to left), their relative
// addresses a folder up, their links to the site's other translated pages to
// those of their language, their canonical address and Open Graph locale,
// the alternates search engines read (hreflang), the language menus filled,
// and their structured data in their language.

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// parse parses a page, with the elements of its noscript as elements, so
// that their words translate too.
func parse(src []byte) (*html.Node, error) {
	return html.ParseWithOptions(bytes.NewReader(src), html.ParseOptionEnableScripting(false))
}

func render(doc *html.Node) ([]byte, error) {
	var b bytes.Buffer
	if err := html.Render(&b, doc); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// find returns the first element under n for which ok holds.
func find(n *html.Node, ok func(*html.Node) bool) *html.Node {
	if n.Type == html.ElementNode && ok(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := find(c, ok); f != nil {
			return f
		}
	}
	return nil
}

// each calls f with each element under n.
func each(n *html.Node, f func(*html.Node)) {
	if n.Type == html.ElementNode {
		f(n)
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		each(c, f)
		c = next
	}
}

func element(a atom.Atom, attrs ...string) *html.Node {
	n := &html.Node{Type: html.ElementNode, DataAtom: a, Data: a.String()}
	for i := 0; i+1 < len(attrs); i += 2 {
		n.Attr = append(n.Attr, html.Attribute{Key: attrs[i], Val: attrs[i+1]})
	}
	return n
}

// builtFor is the address the English page was built for, from its
// <html data-base>: the GitHub Pages copy's, the Cloudflare copy's, or the
// site checks' 127.0.0.1. Zola writes the site's own links, as the FAQ's
// to the docs, with it. Empty when the page doesn't say.
func builtFor(doc *html.Node) string {
	root := find(doc, func(n *html.Node) bool { return n.DataAtom == atom.Html })
	if root == nil || attr(root, "data-base") == "" {
		return ""
	}
	return slash(attr(root, "data-base"))
}

// slash is the address u with one slash at its end.
func slash(u string) string {
	return strings.TrimRight(u, "/") + "/"
}

// rebase writes the site's own addresses in s at to instead of from: the
// English of a piece, as one copy of the site has it, as another has it.
func rebase(s, from, to string) string {
	if from == "" || to == "" || from == to {
		return s
	}
	return strings.ReplaceAll(s, from, to)
}

// rebaseTable is table, keyed and translated with the site's addresses at
// to instead of from.
func rebaseTable(table map[string]string, from, to string) map[string]string {
	if from == "" || to == "" || from == to {
		return table
	}
	out := make(map[string]string, len(table))
	for k, v := range table {
		out[rebase(k, from, to)] = rebase(v, from, to)
	}
	return out
}

// relative reports whether the address u is relative to the page: not a
// fragment, a path from the root, another site's, or data.
func relative(u string) bool {
	u = strings.TrimSpace(u)
	return u != "" && !strings.HasPrefix(u, "#") && !strings.HasPrefix(u, "/") &&
		!strings.Contains(u, ":")
}

// up has the relative addresses of n start with prefix, the way from a
// language's copy of a page to its English one's folder: on the landing page,
// a folder up, as "assets/icon.png" is "../assets/icon.png"; on a theme's, up
// to the root and down to it again, "../../../themes/dracula/".
func up(n *html.Node, prefix string) {
	for i, a := range n.Attr {
		switch a.Key {
		case "src", "href", "poster":
			if relative(a.Val) {
				n.Attr[i].Val = prefix + strings.TrimSpace(a.Val)
			}
		case "srcset":
			parts := strings.Split(a.Val, ",")
			for j, p := range parts {
				p = strings.TrimSpace(p)
				if relative(p) {
					parts[j] = prefix + p
				} else {
					parts[j] = p
				}
			}
			n.Attr[i].Val = strings.Join(parts, ", ")
		}
	}
}

// link is the address of the page at path in the language to from its page in
// the language from: "./" for the English one's itself, "../hi/themes/" from
// the English Themes page's to the Hindi one's.
func link(from, to language, path string) string {
	if from.Dir == "" && to.Dir == "" {
		return "./"
	}
	return strings.Repeat("../", strings.Count(from.path()+path, "/")) + to.path() + path
}

// depth is how many folders under the root the page of l at path is.
func depth(l language, path string) int { return strings.Count(l.path()+path, "/") }

// translatedPage reports whether the site's own address rest, after its root,
// is of a page that has a copy in each language: the landing page, with its
// fragments, and the Themes pages.
func translatedPage(rest string) bool {
	rest, _, _ = strings.Cut(rest, "#")
	return rest == "" || rest == "themes/" || strings.HasPrefix(rest, "themes/") && strings.HasSuffix(rest, "/")
}

// localize has the links of doc, built for the address built, to the site's
// pages that have a copy in each language go to those of l.
func localize(doc *html.Node, l language, built string) {
	if l.Dir == "" || built == "" {
		return
	}
	each(doc, func(n *html.Node) {
		if n.DataAtom != atom.A {
			return
		}
		for i, a := range n.Attr {
			if a.Key == "href" && strings.HasPrefix(a.Val, built) && translatedPage(strings.TrimPrefix(a.Val, built)) {
				n.Attr[i].Val = built + l.path() + strings.TrimPrefix(a.Val, built)
			}
		}
	})
}

// finish makes doc the page of l at path, at canonical (the site's address for
// search engines) + l.path() + path: see the file's comment. A page finished
// once finishes the same again.
func finish(doc *html.Node, l language, canonical, path string) {
	canonical = strings.TrimRight(canonical, "/") + "/"
	url := canonical + l.path() + path
	root := find(doc, func(n *html.Node) bool { return n.DataAtom == atom.Html })
	head := find(doc, func(n *html.Node) bool { return n.DataAtom == atom.Head })
	if root == nil || head == nil {
		return
	}
	setAttr(root, "lang", l.Tag)
	if l.RTL {
		setAttr(root, "dir", "rtl")
	}
	// The address the page was built for has done its work (builtFor).
	localize(doc, l, builtFor(doc))
	root.Attr = slices.DeleteFunc(root.Attr, func(a html.Attribute) bool { return a.Key == "data-base" })
	if l.Dir != "" {
		setAttr(root, "data-root", strings.Repeat("../", depth(l, path)))
		// The English page's relative addresses, from the language's copy: a
		// folder up for each of the copy's, and down the page's path again.
		prefix := strings.Repeat("../", depth(l, path)) + path
		each(doc, func(n *html.Node) { up(n, prefix) })
	}
	// What a page finished before has: its alternates and locales.
	each(head, func(n *html.Node) {
		if (n.DataAtom == atom.Link && attr(n, "hreflang") != "") ||
			(n.DataAtom == atom.Meta && attr(n, "property") == "og:locale:alternate") {
			n.Parent.RemoveChild(n)
		}
	})
	var canon *html.Node
	each(head, func(n *html.Node) {
		switch {
		case n.DataAtom == atom.Link && attr(n, "rel") == "canonical":
			setAttr(n, "href", url)
			canon = n
		case n.DataAtom == atom.Meta && attr(n, "property") == "og:url":
			setAttr(n, "content", url)
		case n.DataAtom == atom.Meta && attr(n, "property") == "og:locale":
			setAttr(n, "content", l.Locale)
			for i := len(languages) - 1; i >= 0; i-- {
				if o := languages[i]; o.Tag != l.Tag {
					n.Parent.InsertBefore(element(atom.Meta, "property", "og:locale:alternate", "content", o.Locale), n.NextSibling)
				}
			}
		}
	})
	// The alternates: each language's page, and English's as the one for
	// any other language.
	var alts []*html.Node
	for _, o := range languages {
		alts = append(alts, element(atom.Link, "rel", "alternate", "hreflang", o.Tag, "href", canonical+o.path()+path))
	}
	alts = append(alts, element(atom.Link, "rel", "alternate", "hreflang", "x-default", "href", canonical+path))
	for i := len(alts) - 1; i >= 0; i-- {
		if canon != nil {
			head.InsertBefore(alts[i], canon.NextSibling)
		} else {
			head.AppendChild(alts[i])
		}
	}
	// The language menus, and the name of the one shown.
	each(doc, func(n *html.Node) {
		if _, ok := attrOK(n, "data-lang-name"); ok {
			replaceText(n, l.Name)
		}
		if _, ok := attrOK(n, "data-languages"); !ok {
			return
		}
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			n.RemoveChild(c)
			c = next
		}
		for _, o := range languages {
			a := element(atom.A, "href", link(l, o, path), "hreflang", o.Tag, "lang", o.Tag)
			if o.RTL {
				setAttr(a, "dir", "rtl")
			}
			if o.Tag == l.Tag {
				setAttr(a, "aria-current", "page")
			}
			a.AppendChild(&html.Node{Type: html.TextNode, Data: o.Name})
			li := element(atom.Li)
			li.AppendChild(a)
			n.AppendChild(li)
		}
	})
	// The structured data: the page's language, and its address.
	each(head, func(n *html.Node) {
		if n.DataAtom != atom.Script || attr(n, "type") != "application/ld+json" || n.FirstChild == nil {
			return
		}
		var data any
		if json.Unmarshal([]byte(n.FirstChild.Data), &data) != nil {
			return
		}
		var visit func(x any)
		visit = func(x any) {
			switch x := x.(type) {
			case map[string]any:
				if _, ok := x["inLanguage"]; ok {
					x["inLanguage"] = l.Tag
					if t, _ := x["@type"].(string); t == "WebSite" || t == "FAQPage" {
						x["url"] = url
					}
				}
				for _, v := range x {
					visit(v)
				}
			case []any:
				for _, v := range x {
					visit(v)
				}
			}
		}
		visit(data)
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(true)
		if enc.Encode(data) == nil {
			n.FirstChild.Data = strings.TrimSpace(b.String())
		}
	})
}

func attrOK(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

// replaceText makes text the only child of n.
func replaceText(n *html.Node, text string) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		c = next
	}
	n.AppendChild(&html.Node{Type: html.TextNode, Data: text})
}

// page makes the page of l at path from the English page src, with table, the
// translations of its units, at canonical: the page, and the English of
// the units it has no translation for, as the canonical copy has it.
func page(src []byte, l language, table map[string]string, canonical, path string) ([]byte, []string, error) {
	doc, err := parse(src)
	if err != nil {
		return nil, nil, err
	}
	var missing []string
	if l.Dir != "" {
		// The table is keyed by the English as the canonical copy has it;
		// a page built for another address has that address in its links.
		built, home := builtFor(doc), slash(canonical)
		missing = translate(doc, rebaseTable(table, home, built))
		for i, m := range missing {
			missing[i] = rebase(m, built, home)
		}
	}
	finish(doc, l, canonical, path)
	out, err := render(doc)
	return out, missing, err
}
