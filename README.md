# weather

A command line for weather.

`weather` is a single pure-Go binary. It reads public weather data
over plain HTTPS, shapes it into clean records, and prints output that pipes
into the rest of your tools. No API key, nothing to run alongside it.

The same package is also a [resource-URI driver](#use-it-as-a-resource-uri-driver),
so a host program like [ant](https://github.com/tamnd/ant) can address
weather as `weather://` URIs.

## Install

```bash
go install github.com/tamnd/weather-cli/cmd/weather@latest
```

Or grab a prebuilt binary from the [releases](https://github.com/tamnd/weather-cli/releases), or run
the container image:

```bash
docker run --rm ghcr.io/tamnd/weather:latest --help
```

## Usage

```bash
weather page <path>                      # fetch one page as a record
weather page <path> -o json              # as JSON, ready for jq
weather page <path> --template '{{.Body}}'  # just the readable body text
weather links <path>                     # the pages it links to, one per line
weather --help                           # the whole command tree
```

Every command shares one output contract: `-o table|json|jsonl|csv|tsv|url|raw`,
`--fields` to pick columns, `--template` for a custom line, and `-n` to limit.
The default adapts to where output goes (a table on a terminal, JSONL in a
pipe), so the same command reads well by hand and parses cleanly downstream.

This is a fresh scaffold. It ships one example resource type, `page`, wired end
to end. Model the real weather records in `weather/` and declare their
operations in `weather/domain.go`; each one becomes a command, an HTTP
route, and an MCP tool at once.

## Serve it

The same operations are available over HTTP and as an MCP tool set for agents,
with no extra code:

```bash
weather serve --addr :7777    # GET /v1/page/<path>  returns NDJSON
weather mcp                   # speak MCP over stdio
```

## Use it as a resource-URI driver

`weather` registers a `weather` domain the way a program registers a
database driver with `database/sql`. A host enables it with one blank import:

```go
import _ "github.com/tamnd/weather-cli/weather"
```

Then [ant](https://github.com/tamnd/ant) (or any program that links the package)
dereferences `weather://` URIs without knowing anything about weather:

```bash
ant get weather://page/<path>   # fetch the record
ant cat weather://page/<path>   # just the body text
ant ls  weather://page/<path>   # the pages it links to, each addressable
ant url weather://page/<path>   # the live https URL
```

## Development

```
cmd/weather/   thin main: hands cli.NewApp to kit.Run
cli/                 assembles the kit App from the weather domain
weather/                the library: HTTP client, data models, and domain.go (the driver)
docs/                tago documentation site
```

```bash
make build      # ./bin/weather
make test       # go test ./...
make vet        # go vet ./...
```

## Releasing

Push a version tag and GitHub Actions runs GoReleaser, which builds the
archives, Linux packages, the multi-arch GHCR image, checksums, SBOMs, and a
cosign signature:

```bash
git tag v0.1.0
git push --tags
```

The Homebrew and Scoop steps self-disable until their tokens exist, so the first
release works with no extra secrets.

## License

Apache-2.0. See [LICENSE](LICENSE).
