# AGENTS.md

MCP server (Go) exposing one Redmine 3.4+ instance. Design: `docs/00_basic_design.md`. Client-side uploads (helper lives in mcp-gateway): `docs/01_staging_upload.md`. Usage: `README.md`.

## Commands

```bash
go build ./...
go test ./...
go vet ./...
gofmt -w .    # the only formatter; no Makefile, no CI, no golangci config

go test ./internal/tools -run TestWriteTools -v   # single test
go test ./internal/redmine -run TestResolve       # one rule set
```

`go.mod` pins `go 1.26.4`; keep it. Sole direct dependency: `github.com/modelcontextprotocol/go-sdk`.

## Deployment

One process serves one Redmine, so this box runs three instances of the same binary through the
template unit `deploy/redmine-mcp@.service`, one env file each (`deploy/env.example`):

| Instance | Env file | Listener |
|---|---|---|
| `neo` (default server) | `~/.config/redmine-mcp-neo/env` | `127.0.0.1:8888` |
| `sh-issue` | `~/.config/redmine-mcp-sh-issue/env` | `127.0.0.1:8891` |
| `sh-signature` | `~/.config/redmine-mcp-sh-signature/env` | `127.0.0.1:8889` |

```bash
install -Dm644 deploy/redmine-mcp@.service ~/.config/systemd/user/redmine-mcp@.service
install -Dm600 deploy/env.example ~/.config/redmine-mcp-neo/env   # per instance, then fill it
go install ./cmd/redmine-mcp
systemctl --user daemon-reload
systemctl --user enable --now redmine-mcp@neo
journalctl --user -u redmine-mcp@neo -f
```

- `MCP_UPLOAD_DIR` must sit under the unit's `ReadWritePaths=%h/.cache/redmine-mcp`; the staging
  directory is the only thing the process writes.
- `whoami` runs at startup: a bad `REDMINE_URL` or `REDMINE_API_KEY` exits the process, so a
  restart loop in `journalctl` means credentials, not the unit.
- Add an instance with a new env file and `redmine-mcp@<name>`; do not duplicate the unit file.

## MCP rules that are easy to break

- **stdout is the JSON-RPC wire under the stdio transport.** One `fmt.Println` corrupts the session. Logs go through `slog` to stderr (as `main` does). Never write to stdout in server code.
- Tools are registered in `internal/tools/tools.go` `Register`. Handlers go through `add()`, which returns one `TextContent` block; return an `error` and the SDK sets `IsError` for you. Do not wrap output in JSON — the compact text format is the product.
- Input schema is inferred from the `In` struct: `jsonschema` tags are descriptions, **no `omitempty` = required**, pointers = optional. There is no hand-written schema.
- HTTP transport is deliberately `Stateless: true, JSONResponse: true`. Do not add per-connection state; both transports serve the same `*mcp.Server`.
- Tool must work over both transports. Quick stdio check: pipe `initialize`, `notifications/initialized`, `tools/list`, `tools/call` lines into the binary and keep stdin open ~2s (closing stdin cancels in-flight calls).
- Annotations matter: read tools use `readOnly`; writes use `write(destructive)`. A new write tool also needs the `guardWrite()` call.

## Architecture boundaries

- `internal/redmine` must not import `mcp`. `internal/tools` must not do HTTP. `internal/format` renders, nothing else. `internal/upload` owns the staging directory and the `POST` route; it imports no MCP or tool types.
- New Redmine call: method on `Client` (`internal/redmine`), type in `types.go`, then a tool in `internal/tools`. Never fetch from a tool handler directly.
- All requests go through `Client.do`: sets `X-Redmine-API-Key`, appends `.json`, retries **GET only** once. Do not retry POST/PUT — it creates duplicate issues.
- `Meta` is the only name→id path (`Resolve`). Any new filter accepting a name must resolve through it, never match locally.
- `whoami` is the startup contract: `main` calls `/users/current.json` and exits on failure. Keep that behavior.

## Redmine 3.4 traps already handled — don't regress

- Base URL may contain a sub-URI (`https://redmine.example.com/redmine`). `Client` joins by string concat; `url.ResolveReference` would drop the prefix.
- 422 bodies carry `errors[]`; surface those strings verbatim.
- `subject` filtering matches the subject only; `q` uses `/search.json` and cannot be combined with filters.
- Textile is the 3.4 default. Only the prompt hint changes with `REDMINE_TEXT_FORMATTING`.
- Closing = a status with `is_closed`; there is no issue-delete API.
- `/users.json` is admin-only: degrade to numeric ids, never fail the whole call.
- Attaching to an **existing** issue is supported: `create_issue` and `update_issue` both take `attach_paths` and `attach_upload_ids`. One manual 3.4.x observation recorded in docs/01_staging_upload.md §5 saw `issue[uploads]` on `PUT` behave **additively** (the earlier attachment stayed); no automated test covers it, so do not "guard" against a replace but also do not claim it verified.

## Tests

- Every test builds its own fake Redmine with `httptest` — there is no `testdata/` or fixture directory.
- `internal/tools/tools_test.go` is the real end-to-end: registers tools on an `mcp.Server` and calls them through an in-memory MCP client. New tool → add assertions there.
- No test has run against a live Redmine. Do not state or imply 3.4 compatibility is verified; `docs/00_basic_design.md` §10 has the pending docker integration test.

## Conventions

- Compact, line-oriented output only: `#` header, `-` for empty, UTC `YYYY-MM-DD HH:MMZ`, footer `# returned N of TOTAL`. Truncation must be labelled.
- Errors are one line starting `redmine:`, actionable, and never contain the API key.
- When behavior or a public tool schema changes, update `docs/00_basic_design.md` in the same change — it is kept in sync with the code.
