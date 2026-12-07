package server

import (
	"os"
	"strings"
	"testing"
)

// All of this wiki is invented.
const sampleWiki = `<mediawiki xmlns="http://www.mediawiki.org/xml/export-0.11/">
<siteinfo><sitename>Saltmarsh Wiki</sitename><base>https://saltmarsh.example/wiki/Saltmarsh_Wiki</base></siteinfo>
<page><title>Orla Vance</title><ns>0</ns><revision><text>{{Saltmarsh:Character Template (North)
| name = Orla Vance
| image = [[Image:orla.png|200px]]
| home = [[Tidewall]] &lt;br&gt; [[Low Ferry|the Ferry]]
| trade = Lampwright
| hair colour = grey
}}
{{translation|'''Orla'''|オルラ|Orura}} keeps the lamps of [[Tidewall]].&lt;ref name="a"&gt;Book 1&lt;/ref&gt;{{Qref|chap=2}}

== Personality ==

== History ==
=== Youth ===
She left [[Low Ferry|the Ferry]]. [[File:x.png|thumb|A [[lamp]]]]
* One
** Two
break
** Orphan
# first
# second
{{Quotes|1|Keep it lit.|Orla}}
{{Mystery box|abc}}
{|class="x"
!Year!!Event
|-
|style="color:red"|3||[[The Long Tide|Flood]]
|}
[[Category:Lampwrights]]
[[fr:Orla Vance]]</text></revision></page>
<page><title>Orla Vance/Stage Play</title><ns>0</ns><revision><text>== Changes ==
She sings.</text></revision></page>
<page><title>Old Lamp</title><ns>0</ns><redirect title="Orla Vance"/><revision><text>#REDIRECT [[Orla Vance]]</text></revision></page>
<page><title>Tidewall</title><ns>0</ns><revision><text>A town.</text></revision></page>
<page><title>Talk:Orla Vance</title><ns>1</ns><revision><text>chatter</text></revision></page>
</mediawiki>`

func TestFandomConvert(t *testing.T) {
	w, err := readFandom(sampleWiki)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.articles) != 2 || w.redirects != 1 || w.merged != 1 {
		t.Fatalf("articles %d redirects %d merged %d", len(w.articles), w.redirects, w.merged)
	}
	a := w.articles[0]
	if a.Kind != "Character" {
		t.Errorf("kind %q", a.Kind)
	}
	for _, want := range []string{"**Orla** (オルラ, Orura) keeps", "[[Tidewall]]", "## History", "### Youth", "[[Low Ferry|the Ferry]]", "- One\n  - Two", "\n- Orphan\n", "1. first\n2. second", "> Keep it lit.", "| Year | Event |\n| --- | --- |\n| 3 | [[The Long Tide\\|Flood]] |", "## Stage Play", "### Changes"} {
		if !strings.Contains(a.Body, want) {
			t.Errorf("body is missing %q:\n%s", want, a.Body)
		}
	}
	for _, no := range []string{"Personality", "ref", "Qref", "File:", "{{", "fr:", "Category", "thumb"} {
		if strings.Contains(a.Body, no) {
			t.Errorf("body should not contain %q:\n%s", no, a.Body)
		}
	}
	if len(a.Categories) != 1 || a.Categories[0] != "Lampwrights" || len(a.Aliases) != 1 || a.Aliases[0] != "Old Lamp" || a.Dropped["Mystery box"] != 1 {
		t.Errorf("categories %v aliases %v dropped %v", a.Categories, a.Aliases, a.Dropped)
	}
}

func TestFandomImport(t *testing.T) {
	repo := blankRepo(t)
	in := FandomInput{XML: sampleWiki, Step: "analyze"}
	out, err := repo.FandomImport(in)
	if err != nil {
		t.Fatal(err)
	}
	kinds := out["kinds"].([]FandomKind)
	if len(kinds) != 2 {
		t.Fatalf("kinds %v", kinds)
	}
	in.Step, in.Mapping = "commit", map[string]string{"Character": "character", "": "location"}
	res, err := repo.FandomImport(in)
	if err != nil {
		t.Fatal(err)
	}
	if res["created"] != 2 || len(res["errors"].([]string)) != 0 {
		t.Fatalf("result %v", res)
	}
	p := repo.resolve("Old Lamp", "")
	if p == nil || p.Title != "Orla Vance" {
		t.Fatalf("alias does not resolve: %v", p)
	}
	if p.Folder != "Saltmarsh Wiki/Character" || p.Fields["home"] != "Tidewall; the Ferry" || suggestType("Clan Templates", repo.Types()) != "faction" || p.Fields["hairColour"] != "grey" {
		t.Errorf("folder %q fields %v", p.Folder, p.Fields)
	}
	if !strings.Contains(p.Body, "https://saltmarsh.example/wiki/Orla_Vance") {
		t.Errorf("no source credit: %s", p.Body)
	}
}

func TestFandomRejectsOtherFiles(t *testing.T) {
	for _, in := range []string{"", "hello", "<html></html>", "<mediawiki><page><title>x</title>"} {
		if _, err := readFandom(in); err == nil {
			t.Errorf("%q was accepted", in)
		}
	}
}

func blankRepo(t *testing.T) *WorldRepo {
	t.Helper()
	repo, err := newEnv(t).m.Create(CreateWorldInput{Name: "Wiki check"})
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

// A local check against a real export: FANDOM_XML=/path/file.xml go test -run FandomFile -v
func TestFandomFile(t *testing.T) {
	path := os.Getenv("FANDOM_XML")
	if path == "" {
		t.Skip("set FANDOM_XML to run")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := readFandom(string(data))
	if err != nil {
		t.Fatal(err)
	}
	repo := blankRepo(t)
	kinds := w.kinds(repo.Types())
	t.Logf("%s: %d articles, %d redirects, %d merged tabs, kinds %v", w.export.Site, len(w.articles), w.redirects, w.merged, kinds)
	mapping := map[string]string{}
	for _, k := range kinds {
		mapping[k.Kind] = "character"
	}
	p := w.plan(mapping, repo.Types())
	t.Logf("new fields %v\ndropped templates %v", p.newFields, topCounts(p.dropped, 25))
	res, err := repo.FandomImport(FandomInput{XML: string(data), Mapping: mapping, Step: "commit"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("created %v skipped %v errors %v", res["created"], res["skipped"], res["errors"])
	leftover := map[string]int{}
	for _, a := range w.articles {
		for _, m := range []string{"{{", "}}", "[[File:", "[[Image:", "<ref", "<br", "'''", "{|", "style=", "\n=="} {
			if strings.Contains(a.Body, m) {
				leftover[m]++
			}
		}
	}
	t.Logf("pages with leftover markup: %v", leftover)
	if out := os.Getenv("FANDOM_DUMP"); out != "" {
		var b strings.Builder
		for _, a := range w.articles {
			b.WriteString("=================== " + a.Title + " [" + a.Kind + "]\n" + a.Body)
		}
		_ = os.WriteFile(out, []byte(b.String()), 0o600)
	}
}
