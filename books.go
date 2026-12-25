package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var editionPath = regexp.MustCompile(`^/books/OL[0-9]+M\.json$`)

func editionRedirect(r *http.Request, via []*http.Request) error {
	if len(via) == 1 && via[0].URL.Host == "openlibrary.org" && strings.HasPrefix(via[0].URL.Path, "/isbn/") && r.URL.Host == "openlibrary.org" && r.URL.Scheme == "https" && r.URL.User == nil && editionPath.MatchString(r.URL.Path) && r.URL.RawQuery == "" {
		return nil
	}
	return http.ErrUseLastResponse
}

func isbn(raw string) string {
	s := strings.NewReplacer("-", "", " ", "", "x", "X").Replace(raw)
	if len(s) != 10 && (len(s) != 13 || (!strings.HasPrefix(s, "978") && !strings.HasPrefix(s, "979"))) {
		return ""
	}
	sum := 0
	for i, c := range s {
		n := int(c - '0')
		if len(s) == 10 && i == 9 && c == 'X' {
			n = 10
		} else if n < 0 || n > 9 {
			return ""
		}
		if len(s) == 10 {
			sum += n * (10 - i)
		} else {
			sum += n * (1 + 2*(i%2))
		}
	}
	if (len(s) == 10 && sum%11 == 0) || (len(s) == 13 && sum%10 == 0) {
		return s
	}
	return ""
}
func (s *server) books(a arguments) (object, error) {
	if a.ISBN != "" {
		id := isbn(a.ISBN)
		if id == "" {
			return nil, errors.New("invalid ISBN-10 or ISBN-13 checksum or format")
		}
		return s.fetch("https://openlibrary.org/isbn/"+id+".json", func(b []byte) (object, error) {
			var e object
			if json.Unmarshal(b, &e) != nil || e["title"] == nil {
				return nil, errors.New("edition unavailable")
			}
			result := object{"source": "Open Library", "isbn": id}
			for _, k := range []string{"title", "key", "isbn_10", "isbn_13", "works", "publishers", "publish_date", "authors", "physical_format"} {
				if v, ok := e[k]; ok {
					result[k] = v
				}
			}
			return result, nil
		})
	}
	q := url.Values{"title": {a.Query}, "fields": {"key,title,author_name,isbn,first_publish_year"}, "limit": {strconv.Itoa(a.Limit)}, "offset": {strconv.Itoa(a.Start)}}
	if a.Author != "" {
		q.Set("author", a.Author)
	}
	return s.fetch("https://openlibrary.org/search.json?"+q.Encode(), func(b []byte) (object, error) {
		var response struct{ Docs []object }
		if json.Unmarshal(b, &response) != nil || response.Docs == nil {
			return nil, errors.New("unrecognized Open Library response")
		}
		for _, doc := range response.Docs {
			ids, _ := doc["isbn"].([]any)
			delete(doc, "isbn")
			grouped := map[string][]string{}
			for _, raw := range ids {
				v, _ := raw.(string)
				if id := isbn(v); id != "" {
					k := "isbn_" + strconv.Itoa(len(id))
					grouped[k] = append(grouped[k], id)
				}
			}
			for k, v := range grouped {
				doc[k] = v
			}
		}
		return object{"source": "Open Library", "results": response.Docs}, nil
	})
}
