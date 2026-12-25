package main

import (
	"errors"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Match only the small set of fields used on Scholar pages. Never execute HTML.
var tags = regexp.MustCompile(`<[^>]*>`)
var href = regexp.MustCompile(`(?i)\bhref=["']([^"']+)["']`)
var paperRow = regexp.MustCompile(`<div\b[^>]*class=["']gs_r(?:\s[^"']*)?["'][^>]*>`)
var pubRow = regexp.MustCompile(`<tr\b[^>]*class=["']gsc_a_tr["'][^>]*>`)
var stats = field("td", "gsc_rsb_std")
var interests = field("a", "gsc_prf_inta")
var profileName = field("div", "gsc_prf_in")
var affiliation = field("div", "gsc_prf_il")
var pubTitle = field("a", "gsc_a_at")
var citations = field("a", "gsc_a_ac")
var year = field("td", "gsc_a_y")
var title = field("h3", "gs_rt")
var authors = field("div", "gs_a")
var abstract = field("div", "gs_rs")
var file = field("div", "gs_or_ggsm")
var links = regexp.MustCompile(`(?s)<a\b[^>]*href=["']([^"']+)["'][^>]*>(.*?)</a>`)

func field(tag, class string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)<` + tag + `\b[^>]*(?:class|id)=["']` + class + `(?:\s[^"']*)?["'][^>]*>(.*?)</` + tag + `>`)
}
func clean(raw string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(raw, ""))), " ")
}
func value(re *regexp.Regexp, row string) string {
	if v := re.FindStringSubmatch(row); v != nil {
		return clean(v[1])
	}
	return ""
}
func number(s string) int { n, _ := strconv.Atoi(strings.ReplaceAll(s, ",", "")); return n }
func link(raw string) string {
	m := href.FindStringSubmatch(raw)
	if m == nil {
		return ""
	}
	u, err := url.Parse(html.UnescapeString(m[1]))
	if err != nil {
		return ""
	}
	if u.Host == "" && strings.HasPrefix(u.Path, "/") {
		u.Scheme = "https"
		u.Host = "scholar.google.com"
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return u.String()
}
func profile(b []byte) (object, error) {
	raw := string(b)
	if !utf8.Valid(b) {
		var buf strings.Builder
		for _, c := range b {
			buf.WriteRune(rune(c))
		}
		raw = buf.String()
	}
	name := value(profileName, raw)
	if name == "" {
		return nil, errors.New("public profile unavailable or markup changed")
	}
	topics := []string{}
	for _, m := range interests.FindAllStringSubmatch(raw, 100) {
		topics = append(topics, clean(m[1]))
	}
	pubs := []object{}
	for _, row := range pubRow.Split(raw, 22)[1:] {
		t := value(pubTitle, row)
		if t == "" {
			continue
		}
		pubs = append(pubs, object{"title": t, "year": value(year, row), "citations": number(value(citations, row)), "url": link(pubTitle.FindString(row)), "cited_by_url": link(citations.FindString(row))})
	}
	result := object{"name": name, "affiliation": value(affiliation, raw), "interests": topics, "publications": pubs}
	m := stats.FindAllStringSubmatch(raw, 6)
	if len(m) == 6 {
		for i, key := range []string{"citedby", "recent_citedby", "h_index", "recent_h_index", "i10_index", "recent_i10_index"} {
			result[key] = number(clean(m[i][1]))
		}
	}
	return result, nil
}
func papers(raw string, limit int) (object, error) {
	rows := []object{}
	for _, row := range paperRow.Split(raw, limit+2)[1:] {
		h := title.FindString(row)
		if h == "" {
			continue
		}
		p := object{"Title": value(title, h), "URL": link(h), "Authors": value(authors, row), "Abstract": value(abstract, row)}
		paperIDs(p, p["URL"].(string))
		if f := link(file.FindString(row)); f != "" {
			p["full_text_url"] = f
		}
		for _, m := range links.FindAllStringSubmatch(row, 50) {
			u, err := url.Parse(html.UnescapeString(m[1]))
			if err != nil || u.Path != "/scholar" {
				continue
			}
			q := u.Query()
			if id := q.Get("cites"); cluster.MatchString(id) {
				p["cluster"] = id
				p["cited_by"] = strings.TrimPrefix(clean(m[2]), "Cited by ")
			}
			if id := q.Get("cluster"); cluster.MatchString(id) {
				p["cluster"] = id
				p["versions"] = clean(m[2])
			}
			if v := strings.Split(q.Get("q"), ":"); len(v) >= 2 && v[0] == "related" && token.MatchString(v[1]) {
				p["related"] = v[1]
			}
		}
		rows = append(rows, p)
		if len(rows) == limit {
			break
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("no recognizable Scholar papers; check for a challenge, empty page or changed markup")
	}
	return object{"source": "supplied HTML", "results": rows}, nil
}

// Collect identifiers only from explicit resolver URLs. Never guess from titles.
func paperIDs(p object, raw string) {
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	id := strings.Trim(u.Path, "/")
	switch strings.ToLower(u.Hostname()) {
	case "doi.org", "dx.doi.org":
		if doi.MatchString(id) {
			p["doi"] = id
		}
	case "pubmed.ncbi.nlm.nih.gov":
		if cluster.MatchString(id) {
			p["pmid"] = id
		}
	case "arxiv.org", "www.arxiv.org":
		if strings.HasPrefix(id, "abs/") || strings.HasPrefix(id, "pdf/") {
			p["arxiv_id"] = strings.TrimSuffix(id[4:], ".pdf")
		}
	}
}
