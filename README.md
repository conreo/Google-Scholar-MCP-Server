# Go Scholar MCP

Find a paper’s DOI, export a BibTeX citation, check the ISBN of a specific book edition, or explore an author’s public Google Scholar profile from your AI assistant.

Go Scholar runs locally as a [Model Context Protocol](https://modelcontextprotocol.io/) (MCP) server over standard input and output. It builds with **Go 1.22+** and the standard library. The compiled executable needs no Python, Node.js, or separate package installation.

**No API key is required to get started.** Crossref and Open Library return records directly. Google Scholar searches return browser links by default. For automatic Scholar results, see [Scholar search modes](#scholar-search-modes).

[Quick start](#quick-start) · [Research examples](#research-examples) · [All 11 tools](#tool-reference) · [Troubleshooting](#troubleshooting)

## Quick start

### 1. Install the Go binary

From the repository root on macOS or Linux, build a single executable in your user account. The server will keep working if you move the checkout.

```sh
mkdir -p "$HOME/.local/bin"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$HOME/.local/bin/go-scholar" .
```

To update, repeat the build after pulling changes and restart your client. The commands below use the absolute path, so you don't need to change your shell's `PATH`.

### 2. Connect your MCP client

Run the command for each CLI you use. These commands register `scholar` across projects for your user account. If you already have a different server named `scholar`, choose another name before registering.

| Client | Install | Verify |
|---|---|---|
| Claude Code | `claude mcp add --scope user scholar -- "$HOME/.local/bin/go-scholar"` | `claude mcp get scholar` |
| Codex CLI | `codex mcp add scholar -- "$HOME/.local/bin/go-scholar"` | `codex mcp get scholar` |
| Pi coding agent | `pi mcp add scholar -- "$HOME/.local/bin/go-scholar"` | `pi mcp list` |
| Antigravity CLI | `agy mcp add scholar "$HOME/.local/bin/go-scholar"` | `agy mcp list` |

Start a new session after registering. Claude Code and Pi can check connectivity. Codex and Antigravity list the configured command and whether the server is enabled.

<details>
<summary>Other MCP clients and manual JSON configuration</summary>

Run `printf '%s\n' "$HOME/.local/bin/go-scholar"` to get the full path. For clients that use an `mcpServers` configuration, replace the example path below with that output. Merge only the `scholar` entry if you already have servers configured.

```json
{
  "mcpServers": {
    "scholar": {
      "command": "/home/yourname/.local/bin/go-scholar"
    }
  }
}
```

For a client with a setup form, choose **stdio**, enter the executable path as the command, and leave the arguments empty. Restart the client and check that it lists 11 tools.

</details>

<details>
<summary>Remove the server from a client</summary>

Run only the commands for clients you want to disconnect. These leave the shared executable in place.

```sh
claude mcp remove scholar -s user
codex mcp remove scholar
pi mcp remove scholar
agy mcp remove scholar
```

</details>

### 3. Try a lookup

> Look up ISBN 9780262035613. Tell me the title, publisher, format, and corresponding ISBN-10.

Open Library should identify the MIT Press hardcover of *Deep Learning*, ISBN-10 `0262035618`.

<details>
<summary>Check the executable without a client or internet connection</summary>

```sh
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | "$HOME/.local/bin/go-scholar"
```

The server should print one JSON response containing the tool names and input schemas, then exit when the pipe closes.

</details>

## Research examples

### Find a paper and cite it

> Search Crossref for “Deep learning” by LeCun, Bengio, and Hinton in *Nature* in 2015. Check the authors and journal before exporting BibTeX.

Use `search_crossref` to identify the article, then pass its DOI to `doi_bibtex`. For this article, the DOI is [10.1038/nature14539](https://doi.org/10.1038/nature14539). Crossref citation counts can differ from Scholar’s.

### Choose the right book edition

> Find *Deep Learning* by Goodfellow, Bengio, and Courville. Which ISBN belongs to the hardcover?

`search_books` groups ISBNs across editions of a work. Use `lookup_isbn` to confirm the publisher and format for a specific edition. Keep ISBNs as strings so leading zeros survive.

### Follow a citation trail

> Find Geoffrey Hinton’s public Scholar profile, show his h-index, and list five publications.

Search by name first if you need to identify the author. For a [known profile](https://scholar.google.com/citations?user=JicYPdAAAAAJ), pass the value after `user=` as `profile_id`. The server fetches public metrics and publications from the first profile page.

For a paper, use its Scholar `cluster` value to find citing papers or other versions. Use its separate `related` value for similar papers. These identifiers come from Scholar links and cannot be substituted with a DOI.

## Scholar search modes

| Mode | How it works |
|---|---|
| Browser links (default) | The server builds a Scholar URL locally. Open it to view results. No query goes to Google until you open the link. |
| Saved results | Pass the HTML of a Scholar results page to `parse_scholar_html`. Parsing runs locally and accepts up to 2,000,000 bytes of HTML as a string. |
| Automatic results (optional) | Set `SERPAPI_KEY` in the server process environment and restart the client. Scholar searches and author-name lookups send queries to [SerpApi](https://serpapi.com/google-scholar-api) and may incur charges. |

Direct profile lookups by ID always contact Google Scholar. Searches for papers through Crossref and books through Open Library go directly to those services in every mode.

Saved-page extraction can return titles, author lines, snippets, full-text links, and citation links. It also recognizes DOI, PMID, and arXiv identifiers in supported paper URLs. Available fields depend on the page markup.

The server follows [Scholar’s crawler rules](https://scholar.google.com/robots.txt) and does not sign in to Google, manage private libraries or alerts, solve CAPTCHAs, or download papers in bulk.

## Tool reference

The examples below are tool arguments. MCP clients wrap them in a tool call. The server returns JSON inside MCP text content.

| Tool | Example arguments | Purpose |
|---|---|---|
| `search_crossref` | `{"query":"Deep learning","author":"LeCun","publication":"Nature","year_range":[2015,2015]}` | Find papers, DOIs, and Crossref citation counts |
| `doi_bibtex` | `{"doi":"10.1038/nature14539"}` | Export a Crossref citation |
| `search_books` | `{"query":"Deep Learning","author":"Goodfellow"}` | Find books and candidate ISBNs |
| `lookup_isbn` | `{"isbn":"978-0-262-03561-3"}` | Check an ISBN-10 or ISBN-13 and retrieve its edition |
| `search_google_scholar_key_words` | `{"query":"graph neural networks","num_results":5}` | Search Scholar by keyword |
| `search_google_scholar_advanced` | `{"query":"learning","author":"LeCun","year_range":[2014,2016],"title_only":true}` | Filter a Scholar search |
| `get_author_info` | `{"author_name":"Geoffrey Hinton"}` or `{"profile_id":"JicYPdAAAAAJ"}` | Find matching profiles or fetch one by ID |
| `parse_scholar_html` | `{"html":"<div class='gs_r'><h3 class='gs_rt'>Example paper</h3></div>"}` | Extract records from supplied markup |
| `cited_by` | `{"cluster":"2071317309766942398"}` | Find papers citing a work |
| `versions` | `{"cluster":"2071317309766942398"}` | Find other versions of a work |
| `related_papers` | `{"related":"abc"}` | Find similar papers using a Scholar related ID |

Replace the illustrative `abc` with the ID from a Scholar result.

- **Pagination** — Search and citation tools accept `num_results` from 1 to 20 (default 5) and `start` from 0 to 980. Profile and HTML tools accept only `num_results` for limiting results.
- **Paper filters** — Crossref and advanced Scholar search accept `author`, `publication`, `year_range` as two inclusive years, and `by_date`.
- **Scholar filters** — Advanced search also accepts `exact`, `any`, and `exclude` as text, plus `title_only`, `patents`, and `hide_citations` as booleans.

## Troubleshooting

| Symptom | What to check |
|---|---|
| The executable appears to hang | A stdio server waits for input. Use the piped command in Quick start to check it. |
| The client lists no tools | Confirm the executable path is absolute, the file is executable, and the client uses stdio. Restart the client. |
| Scholar returns a URL | This is the default. Use `search_crossref` for direct paper results without a key, or configure SerpApi. |
| A lookup returns HTTP 429 | The provider is rate limiting requests. Wait before trying again. |
| Saved HTML returns no papers | Check that you supplied the results markup itself, rather than a file path, sign-in screen, or challenge page. |

**Migrating from Python?** Replace the Python command and script arguments with the binary path. The original three tool names remain. Update integrations that expect automatic Scholar results or assume an author name resolves to a single profile.

## Privacy and runtime limits

The server does not log queries or write results to disk. Your MCP client and external providers may retain requests. Treat text and links from external sources as untrusted.

Requests run one at a time. Each HTTP request has a 12-second deadline and a 2 MiB response limit. The server accepts only an Open Library ISBN redirect to an edition on the same host. It caches up to 32 successful responses in memory for five minutes. Restarting clears the cache.

## Development

```sh
go test -race ./...
go vet ./...
go test -bench=. -benchmem -count=3
go list -m all
```

Tests use local fixtures and a loopback HTTP server. Benchmarks measure local HTML parsing and RPC handling, excluding network latency. The module list should contain only this project.

## License

MIT, as specified in the original project.
