package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

type object = map[string]any
type request struct {
	ID              json.RawMessage
	JSONRPC, Method string
	Params          json.RawMessage
}
type arguments struct {
	ISBN                                                                         string
	Query, Author, Publication, Exact, Exclude, Any, HTML, Cluster, Related, DOI string
	Name                                                                         string `json:"author_name"`
	User                                                                         string `json:"profile_id"`
	Years                                                                        []int  `json:"year_range"`
	Limit                                                                        int    `json:"num_results"`
	Start                                                                        int
	TitleOnly                                                                    bool `json:"title_only"`
	ByDate                                                                       bool `json:"by_date"`
	Patents                                                                      bool
	HideCitations                                                                bool `json:"hide_citations"`
}
type tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Schema      object `json:"inputSchema"`
}

var catalog = map[string]tool{}

func init() {
	add := func(name, desc, fields, required string) {
		props := object{}
		for _, k := range strings.Fields(fields) {
			s := object{"type": "string", "minLength": 1, "maxLength": 512}
			switch k {
			case "num_results":
				s = object{"type": "integer", "minimum": 1, "maximum": 20, "default": 5}
			case "start":
				s = object{"type": "integer", "minimum": 0, "maximum": 980}
			case "year_range":
				s = object{"type": "array", "items": object{"type": "integer", "minimum": 1000, "maximum": 9999}, "minItems": 2, "maxItems": 2}
			case "title_only", "by_date", "patents", "hide_citations":
				s = object{"type": "boolean"}
			case "html":
				s["maxLength"] = 2000000
			}
			props[k] = s
		}
		schema := object{"type": "object", "properties": props, "additionalProperties": false}
		if required != "" {
			schema["required"] = strings.Fields(required)
		}
		catalog[name] = tool{name, desc, schema}
	}
	add("search_google_scholar_key_words", "Search papers. Returns a browser link unless SerpApi is configured.", "query start num_results", "query")
	add("search_google_scholar_advanced", "Search with author, journal, year bounds, exact phrase, any words, exclusions and sorting. Link only unless SerpApi is configured.", "query author publication year_range exact exclude any title_only by_date patents hide_citations start num_results", "query")
	add("get_author_info", "Fetch a public profile by profile_id. With author_name instead, find matching profiles to disambiguate (browser link or SerpApi).", "author_name profile_id num_results", "")
	add("cited_by", "Find papers citing a numeric Scholar cluster ID.", "cluster start num_results", "cluster")
	add("versions", "Find versions of a numeric Scholar cluster ID.", "cluster start num_results", "cluster")
	add("related_papers", "Find similar papers using a Scholar related result ID.", "related start num_results", "related")
	add("parse_scholar_html", "Extract papers from supplied Scholar results HTML locally. No network access.", "html num_results", "html")
	add("search_books", "Find books by title and optional author on Open Library. ISBNs can span multiple editions.", "query author num_results start", "query")
	add("lookup_isbn", "Look up an exact book edition by ISBN-10 or ISBN-13 on Open Library.", "isbn", "isbn")
	add("search_crossref", "Search Crossref directly without a key. Sends search terms to Crossref. Counts and ranking are from Crossref.", "query author publication year_range by_date start num_results", "query")
	add("doi_bibtex", "Fetch publisher citation metadata as BibTeX from Crossref by DOI.", "doi", "doi")
}
func validate(t tool, raw json.RawMessage) (arguments, error) {
	a := arguments{Limit: 5}
	var fields map[string]json.RawMessage
	bad := errors.New("invalid tool arguments")
	if json.Unmarshal(raw, &fields) != nil || fields == nil || json.Unmarshal(raw, &a) != nil {
		return a, bad
	}
	props := t.Schema["properties"].(object)
	for k, v := range fields {
		s, ok := props[k].(object)
		if !ok || string(v) == "null" {
			return a, bad
		}
		if s["type"] == "string" {
			var str string
			if json.Unmarshal(v, &str) != nil || strings.TrimSpace(str) == "" || len(str) > s["maxLength"].(int) {
				return a, bad
			}
		}
	}
	required, _ := t.Schema["required"].([]string)
	for _, k := range required {
		if fields[k] == nil {
			return a, bad
		}
	}
	if a.Limit < 1 || a.Limit > 20 || a.Start < 0 || a.Start > 980 {
		return a, bad
	}
	if y := a.Years; y != nil && (len(y) != 2 || y[0] < 1000 || y[0] > y[1] || y[1] > 9999) {
		return a, bad
	}
	if t.Name == "get_author_info" && (a.Name == "") == (a.User == "") {
		return a, errors.New("provide exactly one of profile_id or author_name")
	}
	return a, nil
}
func (s *server) handle(line []byte) object {
	var r request
	out := object{"jsonrpc": "2.0", "id": nil}
	fail := func(code int, msg string) object { out["error"] = object{"code": code, "message": msg}; return out }
	if !json.Valid(line) {
		return fail(-32700, "Parse error")
	}
	if json.Unmarshal(line, &r) != nil || r.JSONRPC != "2.0" || r.Method == "" {
		return fail(-32600, "Invalid Request")
	}
	if r.ID == nil {
		return nil
	}
	if r.ID[0] != '"' && r.ID[0] != '-' && (r.ID[0] < '0' || r.ID[0] > '9') {
		return fail(-32600, "Invalid ID")
	}
	out["id"] = r.ID
	switch r.Method {
	case "initialize":
		var p struct{ ProtocolVersion string }
		if json.Unmarshal(r.Params, &p) != nil || p.ProtocolVersion == "" {
			return fail(-32602, "Missing protocol version")
		}
		switch p.ProtocolVersion {
		case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
		default:
			p.ProtocolVersion = "2025-11-25"
		}
		out["result"] = object{"protocolVersion": p.ProtocolVersion, "capabilities": object{"tools": object{}}, "serverInfo": object{"name": "go-scholar", "version": "1.0.0"}}
	case "ping":
		out["result"] = object{}
	case "tools/list":
		list := []tool{}
		for _, name := range sortedNames() {
			list = append(list, catalog[name])
		}
		out["result"] = object{"tools": list}
	case "tools/call":
		var call struct {
			Name      string
			Arguments json.RawMessage
		}
		if json.Unmarshal(r.Params, &call) != nil {
			return fail(-32602, "Invalid parameters")
		}
		t, ok := catalog[call.Name]
		if !ok {
			return fail(-32602, "Unknown tool")
		}
		a, err := validate(t, call.Arguments)
		if err != nil {
			return fail(-32602, err.Error())
		}
		value, err := s.run(t.Name, a)
		var content string
		if err != nil {
			content = err.Error()
		} else {
			b, _ := json.Marshal(value)
			content = string(b)
		}
		out["result"] = object{"content": []object{{"type": "text", "text": content}}, "isError": err != nil}
	default:
		return fail(-32601, "Method not found")
	}
	return out
}
func serve(in io.Reader, out io.Writer, s *server) error {
	reader := bufio.NewScanner(in)
	reader.Buffer(make([]byte, 65536), 8<<20)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	for reader.Scan() {
		line := bytes.TrimSpace(reader.Bytes())
		if len(line) == 0 {
			continue
		}
		if reply := s.handle(line); reply != nil {
			if err := enc.Encode(reply); err != nil {
				return err
			}
		}
	}
	return reader.Err()
}
func main() {
	if serve(os.Stdin, os.Stdout, newServer()) != nil {
		fmt.Fprintln(os.Stderr, "stdio failed or input exceeded 8 MiB")
		os.Exit(1)
	}
}
func sortedNames() []string {
	names := make([]string, 0, len(catalog))
	for n := range catalog {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
