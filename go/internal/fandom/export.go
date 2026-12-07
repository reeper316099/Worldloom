// Package fandom reads a MediaWiki XML export (what Fandom's Special:Export produces) and converts its
// wikitext into Worldloom Markdown. It only reads the file it is given; nothing is fetched.
package fandom

import (
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"strings"
)

// MaxPages bounds one import.
const MaxPages = 20000

// RawPage is an article as stored in the export.
type RawPage struct {
	Title    string
	Redirect string // target title when the page is a redirect
	Text     string
}

// Export is the parsed file: articles only (talk, user, template and file pages are ignored).
type Export struct {
	Site  string // wiki name
	Base  string // main page URL
	Pages []RawPage
}

// URL is the address of an article on the source wiki, or "" if the export does not say.
func (e *Export) URL(title string) string {
	u, err := url.Parse(e.Base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	i := strings.Index(u.Path, "/wiki/")
	if i < 0 {
		return ""
	}
	u.Path, u.RawPath, u.RawQuery, u.Fragment = u.Path[:i]+"/wiki/"+strings.ReplaceAll(title, " ", "_"), "", "", ""
	return strings.NewReplacer("(", "%28", ")", "%29").Replace(u.String())
}

// Parse reads the export page by page. Only the last revision of each article is kept.
func Parse(r io.Reader) (*Export, error) {
	d := xml.NewDecoder(r)
	out := &Export{}
	seenRoot := false
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errors.New("this is not a readable XML file")
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !seenRoot {
			if el.Name.Local != "mediawiki" {
				return nil, errors.New("this is not a wiki export (expected a <mediawiki> file)")
			}
			seenRoot = true
			continue
		}
		switch el.Name.Local {
		case "siteinfo":
			var s struct {
				Name string `xml:"sitename"`
				Base string `xml:"base"`
			}
			if err := d.DecodeElement(&s, &el); err != nil {
				return nil, errors.New("the wiki details in this file are damaged")
			}
			out.Site, out.Base = s.Name, s.Base
		case "page":
			var p struct {
				Title    string `xml:"title"`
				NS       string `xml:"ns"`
				Redirect *struct {
					Title string `xml:"title,attr"`
				} `xml:"redirect"`
				Revisions []struct {
					Text string `xml:"text"`
				} `xml:"revision"`
			}
			if err := d.DecodeElement(&p, &el); err != nil {
				return nil, errors.New("a page in this file is damaged or cut off")
			}
			if p.NS != "0" || len(p.Revisions) == 0 {
				continue
			}
			rp := RawPage{Title: strings.TrimSpace(p.Title), Text: p.Revisions[len(p.Revisions)-1].Text}
			if p.Redirect != nil {
				rp.Redirect = p.Redirect.Title
			}
			if len(out.Pages) >= MaxPages {
				return nil, errors.New("this export has more than 20,000 articles; export fewer categories at a time")
			}
			out.Pages = append(out.Pages, rp)
		}
	}
	if !seenRoot {
		return nil, errors.New("this is not a wiki export (expected a <mediawiki> file)")
	}
	return out, nil
}
