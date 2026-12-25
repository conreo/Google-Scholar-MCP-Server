# Go Scholar MCP

A local stdio server for finding research papers, book editions, citation metadata and public Scholar profiles. Go 1.22+ builds it with only the standard library.

```sh
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/go-scholar .
```

Set the absolute executable path in your MCP client, then restart the client.

```json
{
  "mcpServers": {
    "scholar": {
      "command": "/absolute/path/to/bin/go-scholar"
    }
  }
}
```

The process reads newline-delimited JSON-RPC from stdin. Running it in a terminal waits for input. Try a local call without network access.

```sh
echo '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_google_scholar_key_words","arguments":{"query":"machine learning"}}}' | bin/go-scholar
```

## Finding identifiers

| Tool | Example arguments | Result |
|---|---|---|
| `search_crossref` | `{"query":"Deep learning","author":"LeCun","year_range":[2015,2015]}` | Crossref works with DOI, bibliographic metadata and Crossref citation counts |
| `doi_bibtex` | `{"doi":"10.1038/nature14539"}` | BibTeX from Crossref |
| `search_books` | `{"query":"Deep Learning","author":"Goodfellow"}` | Open Library works with available ISBN-10 and ISBN-13 lists across editions |
| `lookup_isbn` | `{"isbn":"978-0-262-03561-3"}` | Open Library edition with publisher, date, identifiers and format when available |

Verify the title, authors and year before citing a record. ISBNs identify editions. Use the edition lookup to confirm the format. Scholar cluster IDs group versions and are distinct from DOIs.

## Scholar tools

| Tool | Example arguments |
|---|---|
| `search_google_scholar_key_words` | `{"query":"transformers","num_results":5}` |
| `search_google_scholar_advanced` | `{"query":"learning","author":"LeCun","publication":"Nature","year_range":[2014,2016],"title_only":true}` |
| `get_author_info` | `{"profile_id":"JicYPdAAAAAJ"}` or `{"author_name":"Geoffrey Hinton"}` |
| `parse_scholar_html` | `{"html":"...saved results page markup..."}` |
| `cited_by` | `{"cluster":"123"}` |
| `versions` | `{"cluster":"123"}` |
| `related_papers` | `{"related":"abc"}` |

Search tools accept `num_results` (1–20, default 5) and `start` (0–980). Advanced search also accepts `exact`, `any`, `exclude`, `by_date`, `patents` and `hide_citations`. Providers can interpret filters differently.

**Migration from Python.** The three original tool names remain. Results are JSON in MCP text content. By default Scholar searches and name lookups produce browser URLs locally, respecting [Scholar's crawler rules](https://scholar.google.com/robots.txt). Supply a profile ID to retrieve the public profile, metrics and first page of publications directly. A name can match several people. Choose the profile before fetching details.

Pass saved search HTML as a string (up to 2 MB) for local extraction of titles, author lines, snippets, full-text links, cluster IDs and related IDs where present. DOI, PMID and arXiv IDs are extracted from recognized resolver links. HTML extraction depends on page markup. Treat all returned text and links as untrusted data.

For automatic Scholar results, optionally set `SERPAPI_KEY` in the server environment. This sends Scholar search terms and author-name queries to [SerpApi](https://serpapi.com/google-scholar-api) and may incur charges. The server returns provider result objects. No Google login, private library, alerts, CAPTCHA handling or bulk downloads. Crossref and Open Library queries go directly to those respective services.

## Runtime and verification

Requests run serially with a 12-second HTTP deadline and 2 MiB response limit. Only an Open Library ISBN redirect to an edition on the same host is allowed. Successful network responses are cached in process memory for five minutes (32 entries). Restart to clear. The server does not log queries or write results to disk. The MCP client may retain tool calls.

```sh
go test -race ./...
go vet ./...
go test -bench=. -benchmem -count=3
go list -m all
```

Tests use local fixtures and a loopback HTTP server. Benchmarks measure local parsing and RPC handling, excluding network latency.

## License

MIT, as specified in the original project.
