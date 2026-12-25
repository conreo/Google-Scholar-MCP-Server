package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

func crossrefURL(a arguments) string {
	q := url.Values{"query.bibliographic": {a.Query}, "rows": {strconv.Itoa(a.Limit)}, "offset": {strconv.Itoa(a.Start)}, "select": {"title,author,abstract,DOI,URL,published,is-referenced-by-count,container-title"}}
	if a.Author != "" {
		q.Set("query.author", a.Author)
	}
	if a.Publication != "" {
		q.Set("query.container-title", a.Publication)
	}
	if a.Years != nil {
		q.Set("filter", "from-pub-date:"+strconv.Itoa(a.Years[0])+",until-pub-date:"+strconv.Itoa(a.Years[1]))
	}
	if a.ByDate {
		q.Set("sort", "published")
		q.Set("order", "desc")
	}
	return "https://api.crossref.org/works?" + q.Encode()
}
func crossref(b []byte) (object, error) {
	var response struct {
		Message struct {
			Items []struct {
				Title              []string
				Venue              []string `json:"container-title"`
				Author             []struct{ Given, Family, Name string }
				Abstract, DOI, URL string
				Published          struct {
					Parts [][]int `json:"date-parts"`
				}
				Cited int `json:"is-referenced-by-count"`
			}
		}
	}
	if json.Unmarshal(b, &response) != nil || response.Message.Items == nil {
		return nil, errors.New("unrecognized Crossref response")
	}
	rows := []object{}
	for _, item := range response.Message.Items {
		authors := []string{}
		for _, a := range item.Author {
			name := strings.TrimSpace(a.Given + " " + a.Family)
			if name == "" {
				name = a.Name
			}
			if name != "" {
				authors = append(authors, name)
			}
		}
		row := object{"Title": clean(strings.Join(item.Title, " ")), "Authors": strings.Join(authors, ", "), "Abstract": clean(item.Abstract), "URL": item.URL, "doi": item.DOI, "venue": strings.Join(item.Venue, " "), "crossref_citations": item.Cited}
		if d := item.Published.Parts; len(d) > 0 && len(d[0]) > 0 {
			row["year"] = d[0][0]
		}
		rows = append(rows, row)
	}
	return object{"source": "Crossref", "results": rows}, nil
}
