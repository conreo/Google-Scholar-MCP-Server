package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const scholar = "https://scholar.google.com"

var token = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var cluster = regexp.MustCompile(`^[0-9]{1,22}$`)
var doi = regexp.MustCompile(`^10\.[0-9]{4,9}/[^\s]+$`)

type entry struct {
	value object
	until time.Time
}
type server struct {
	client *http.Client
	key    string
	cache  map[string]entry
}

func newServer() *server {
	return &server{client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: editionRedirect}, key: os.Getenv("SERPAPI_KEY"), cache: map[string]entry{}}
}

// Requests are processed serially on stdio. Only successful public responses are cached.
func (s *server) fetch(address string, parse func([]byte) (object, error)) (object, error) {
	if e, ok := s.cache[address]; ok && time.Now().Before(e.until) {
		return e.value, nil
	}
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil, errors.New("invalid request")
	}
	req.Header.Set("User-Agent", "GoScholarMCP/1.0")
	res, err := s.client.Do(req)
	if err != nil {
		return nil, errors.New("upstream unavailable or timed out")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
	case 429:
		return nil, errors.New("upstream rate limit reached; retry later")
	default:
		return nil, fmt.Errorf("upstream HTTP %d; redirects and sign-in are unsupported", res.StatusCode)
	}
	const max = 2 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || len(body) > max {
		return nil, errors.New("response incomplete or exceeds 2 MiB")
	}
	result, err := parse(body)
	if err != nil {
		return nil, err
	}
	if len(s.cache) >= 32 {
		for k := range s.cache {
			delete(s.cache, k)
			break
		}
	}
	s.cache[address] = entry{result, time.Now().Add(5 * time.Minute)}
	return result, nil
}
func (s *server) run(name string, a arguments) (object, error) {
	params := url.Values{"hl": {"en"}, "num": {strconv.Itoa(a.Limit)}, "start": {strconv.Itoa(a.Start)}}
	path := "/scholar"
	engine := "google_scholar"
	switch name {
	case "parse_scholar_html":
		return papers(string(a.HTML), a.Limit)
	case "search_books", "lookup_isbn":
		return s.books(a)
	case "search_crossref":
		return s.fetch(crossrefURL(a), crossref)
	case "doi_bibtex":
		if !doi.MatchString(a.DOI) {
			return nil, errors.New("expected a DOI starting with 10.")
		}
		return s.fetch("https://api.crossref.org/works/"+url.PathEscape(a.DOI)+"/transform/application/x-bibtex", func(b []byte) (object, error) {
			text := strings.TrimSpace(string(b))
			if !strings.HasPrefix(text, "@") {
				return nil, errors.New("no BibTeX returned")
			}
			return object{"source": "Crossref", "doi": a.DOI, "bibtex": text}, nil
		})
	case "get_author_info":
		if a.User != "" {
			if !token.MatchString(a.User) {
				return nil, errors.New("invalid profile ID")
			}
			address := scholar + "/citations?user=" + a.User + "&hl=en"
			result, err := s.fetch(address, profile)
			if err != nil {
				return nil, err
			}
			copy := object{}
			for k, v := range result {
				copy[k] = v
			}
			pubs := result["publications"].([]object)
			copy["publications"] = pubs[:min(len(pubs), a.Limit)]
			copy["url"] = address
			return copy, nil
		}
		engine = "google_scholar_profiles"
		path = "/citations"
		params = url.Values{"view_op": {"search_authors"}, "mauthors": {a.Name}, "hl": {"en"}}
	case "related_papers":
		if !token.MatchString(a.Related) {
			return nil, errors.New("invalid related ID")
		}
		params.Set("q", "related:"+a.Related+":scholar.google.com/")
	case "versions", "cited_by":
		if !cluster.MatchString(a.Cluster) {
			return nil, errors.New("expected a numeric cluster ID")
		}
		if name == "versions" {
			params.Set("cluster", a.Cluster)
		} else {
			params.Set("cites", a.Cluster)
		}
	default:
		params.Set("q", a.Query)
		for k, v := range map[string]string{"as_sauthors": a.Author, "as_publication": a.Publication, "as_epq": a.Exact, "as_eq": a.Exclude, "as_oq": a.Any} {
			if v != "" {
				params.Set(k, v)
			}
		}
		if a.Years != nil {
			params.Set("as_ylo", strconv.Itoa(a.Years[0]))
			params.Set("as_yhi", strconv.Itoa(a.Years[1]))
		}
		if a.TitleOnly {
			params.Set("as_occt", "title")
		}
		if a.ByDate {
			params.Set("scisbd", "1")
		}
		if a.HideCitations {
			params.Set("as_vis", "1")
		}
		if a.Patents {
			params.Set("as_sdt", "7")
		} else {
			params.Set("as_sdt", "0")
		}
	}
	link := scholar + path + "?" + params.Encode()
	if s.key == "" {
		return object{"mode": "browser", "url": link, "message": "Open in browser. For papers, pass saved results to parse_scholar_html."}, nil
	}
	params.Del("view_op")
	params.Set("num", strconv.Itoa(a.Limit))
	if engine == "google_scholar" {
		// SerpApi supports Scholar search operators in q.
		q := params.Get("q")
		for _, pair := range [][2]string{{"as_sauthors", "author:"}, {"as_publication", "source:"}, {"as_epq", ""}, {"as_eq", "-"}} {
			if v := params.Get(pair[0]); v != "" {
				q += " " + pair[1] + strconv.Quote(v)
				params.Del(pair[0])
			}
		}
		if v := strings.Fields(params.Get("as_oq")); len(v) > 0 {
			q += " (" + strings.Join(v, " OR ") + ")"
			params.Del("as_oq")
		}
		if a.TitleOnly {
			q = "allintitle:" + q
			params.Del("as_occt")
		}
		if q != "" {
			params.Set("q", q)
		}
	}
	params.Set("engine", engine)
	params.Set("api_key", s.key)
	return s.fetch("https://serpapi.com/search.json?"+params.Encode(), func(b []byte) (object, error) {
		var data struct {
			Error   string
			Authors []object
			Organic []object `json:"organic_results"`
		}
		if json.Unmarshal(b, &data) != nil || data.Error != "" {
			return nil, errors.New("SerpApi search failed; check credentials and quota")
		}
		rows := data.Organic
		if engine == "google_scholar_profiles" {
			rows = data.Authors
		}
		if rows == nil {
			return nil, errors.New("provider returned no recognized results")
		}
		for _, r := range rows {
			if address, ok := r["link"].(string); ok {
				paperIDs(r, address)
			}
		}
		return object{"source": "SerpApi", "url": link, "results": rows[:min(a.Limit, len(rows))]}, nil
	})
}
