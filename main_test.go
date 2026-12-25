package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const sample = `<div class="gs_r gs_or gs_scl"><div class="gs_or_ggsm"><a href="https://example.org/pdf">PDF</a></div><div class="gs_ri"><h3 class="gs_rt"><a href="https://example.org/x">A &amp; <b>B</b></a></h3><div class="gs_a">Lee, 2022</div><div class="gs_rs">Text</div><a href="/scholar?cites=123&amp;hl=en">Cited by 17</a><a href="/scholar?q=related:abc:scholar.google.com/">Related articles</a><a href="/scholar?cluster=123">All 3 versions</a></div></div>`

func TestPapers(t *testing.T) {
	r, err := papers(sample+sample, 1)
	if err != nil {
		t.Fatal(err)
	}
	rows := r["results"].([]object)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	for k, want := range map[string]string{"Title": "A & B", "URL": "https://example.org/x", "full_text_url": "https://example.org/pdf", "related": "abc", "cluster": "123", "cited_by": "17", "versions": "All 3 versions", "Abstract": "Text", "Authors": "Lee, 2022"} {
		if rows[0][k] != want {
			t.Errorf("%s: %v", k, rows)
		}
	}
	if _, err := papers("Sign in", 1); err == nil {
		t.Fatal("unrecognized markup accepted")
	}
}
func TestProfile(t *testing.T) {
	html := `<div id="gsc_prf_in">A</div><div class="gsc_prf_il">University <a>of X</a></div><a class="gsc_prf_inta gs_ibl">AI</a>`
	for _, n := range []int{200, 100, 10, 5, 9, 3} {
		html += fmt.Sprintf(`<td class="gsc_rsb_std">%d</td>`, n)
	}
	html += `<tr class="gsc_a_tr"><a class="gsc_a_at">Paper</a><td class="gsc_a_y"><span>2001</span></td>`
	p, err := profile([]byte(html))
	if err != nil || p["affiliation"] != "University of X" || p["h_index"] != 10 || p["recent_i10_index"] != 3 || p["publications"].([]object)[0]["year"] != "2001" {
		t.Fatal(p, err)
	}
}
func TestStdio(t *testing.T) {
	var out bytes.Buffer
	input := `{"jsonrpc":"2.0","method":"initialize","params":{"protocolVersion":"2025-03-26"},"id":1}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","method":"tools/list","id":2}
{"jsonrpc":"2.0","method":"tools/call","id":"a","params":{"name":"search_google_scholar_advanced","arguments":{"query":"C++ & Go","author":"Y","year_range":[2001,2010],"by_date":true}}}
{"jsonrpc":"2.0","method":"tools/call","id":4,"params":{"name":"cited_by","arguments":{"cluster":"123"}}}
`
	s := newServer()
	s.key = ""
	if err := serve(strings.NewReader(input), &out, s); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], "2025-03-26") || strings.Count(lines[1], "inputSchema") != 11 {
		t.Fatal(out.String())
	}
	for _, line := range lines {
		if !json.Valid([]byte(line)) {
			t.Fatal(line)
		}
	}
	for _, q := range []string{"C%2B%2B+%26+Go", "as_sauthors=Y", "as_ylo=2001", "as_yhi=2010", "scisbd=1"} {
		if !strings.Contains(lines[2], q) {
			t.Error(lines[2])
		}
	}
	if !strings.Contains(lines[3], "cites=123") {
		t.Fatal(lines[3])
	}
}
func TestBadArgs(t *testing.T) {
	for _, raw := range []string{`{}`, `{"query":" "}`, `{"query":"q","year_range":[2021,2000]}`, `{"query":"q","year_range":[]}`, `{"query":"q","num_results":0}`, `{"query":"q","extra":1}`} {
		if _, err := validate(catalog["search_google_scholar_advanced"], []byte(raw)); err == nil {
			t.Error(raw)
		}
	}
}
func TestHTTP(t *testing.T) {
	hits := 0
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/limit":
			w.WriteHeader(429)
		case "/redirect":
			http.Redirect(w, r, "/ok", 302)
		case "/big":
			fmt.Fprint(w, strings.Repeat("x", 2<<20+1))
		default:
			hits++
			fmt.Fprint(w, `{"message":{"items":[{"title":["Test"],"published":{"date-parts":[[2020]]}}]}}`)
		}
	}))
	defer host.Close()
	s := newServer()
	for _, path := range []string{"/redirect", "/big", "/limit"} {
		if _, err := s.fetch(host.URL+path, crossref); err == nil {
			t.Fatal(path)
		}
	}
	for range 2 {
		v, err := s.fetch(host.URL+"/ok", crossref)
		if err != nil || v["results"].([]object)[0]["year"] != 2020 {
			t.Fatal(v, err)
		}
	}
	if hits != 1 {
		t.Fatal(hits)
	}
}
func TestLinks(t *testing.T) {
	s := newServer()
	s.key = ""
	for name, want := range map[string]string{"related_papers": "related:abc:scholar.google.com/", "versions": "cluster=123", "get_author_info": "mauthors=Alan"} {
		r, err := s.run(name, arguments{Related: "abc", Cluster: "123", Name: "Alan", Limit: 5})
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.QueryUnescape(r["url"].(string))
		if !strings.Contains(u, want) {
			t.Error(u)
		}
	}
}
func BenchmarkParseTen(b *testing.B) {
	raw := strings.Repeat(sample, 10)
	b.ReportAllocs()
	for range b.N {
		r, err := papers(raw, 10)
		if err != nil || len(r["results"].([]object)) != 10 {
			b.Fatal(err)
		}
	}
}
func BenchmarkKeywordRPC(b *testing.B) {
	s := newServer()
	s.key = ""
	raw := []byte(`{"jsonrpc":"2.0","method":"tools/call","id":2,"params":{"name":"search_google_scholar_key_words","arguments":{"query":"machine learning"}}}`)
	b.ReportAllocs()
	for range b.N {
		r := s.handle(raw)
		if r["result"].(object)["isError"] != false {
			b.Fatal(r)
		}
	}
}

func TestISBN(t *testing.T) {
	for input, want := range map[string]string{"978-0-262-03561-3": "9780262035613", "0262035618": "0262035618", "0-8044-2957-x": "080442957X", "9780262035619": "", "0262035619": "", "abc": ""} {
		if got := isbn(input); got != want {
			t.Errorf("%q gave %q", input, got)
		}
	}
}

func TestPaperIDs(t *testing.T) {
	for address, key := range map[string]string{"https://doi.org/10.1038/nature14539": "doi", "https://pubmed.ncbi.nlm.nih.gov/1234/": "pmid", "https://arxiv.org/pdf/1706.03762.pdf": "arxiv_id"} {
		r, err := papers(strings.Replace(sample, "https://example.org/x", address, 1), 1)
		if err != nil || r["results"].([]object)[0][key] == nil {
			t.Errorf("%s %v %v", address, r, err)
		}
	}
}
