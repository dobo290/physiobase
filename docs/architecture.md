# Architecture

- **Go** standard library, including the `net/http` router and `html/template`
- **SQLite** through [modernc.org/sqlite](https://modernc.org/sqlite) (pure Go, no cgo), FTS5 for search
- **goldmark** for Markdown (raw HTML disabled)
- **bcrypt** from `golang.org/x/crypto`
- **Pico CSS**, vendored; no frontend build step

The current assessment form is defined once as data in
[`internal/befund/schema.go`](../internal/befund/schema.go). The input form,
print view, comparison and import are all generated from it. A new field added
there appears everywhere.

The planned declarative template format, versioned schema storage, standalone assessment mode and community registry are described in [the roadmap](../ROADMAP.md). They are not yet implemented.
