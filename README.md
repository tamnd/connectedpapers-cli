# cp

Browse academic paper similarity graphs

`cp` is a single pure-Go binary. It reads public connectedpapers data
over plain HTTPS, shapes it into clean records, and prints output that pipes
into the rest of your tools. No API key, nothing to run alongside it.

The same package is also a [resource-URI driver](#use-it-as-a-resource-uri-driver),
so a host program like [ant](https://github.com/tamnd/ant) can address
connectedpapers as `connectedpapers://` URIs.

## Install

```bash
go install github.com/tamnd/connectedpapers-cli/cmd/cp@latest
```

Or grab a prebuilt binary from the [releases](https://github.com/tamnd/connectedpapers-cli/releases), or run
the container image:

```bash
docker run --rm ghcr.io/tamnd/cp:latest --help
```

## Usage

```bash
cp page <path>                      # fetch one page as a record
cp page <path> -o json              # as JSON, ready for jq
cp page <path> --template '{{.Body}}'  # just the readable body text
cp links <path>                     # the pages it links to, one per line
cp --help                           # the whole command tree
```

Every command shares one output contract: `-o table|json|jsonl|csv|tsv|url|raw`,
`--fields` to pick columns, `--template` for a custom line, and `-n` to limit.
The default adapts to where output goes (a table on a terminal, JSONL in a
pipe), so the same command reads well by hand and parses cleanly downstream.

This is a fresh scaffold. It ships one example resource type, `page`, wired end
to end. Model the real connectedpapers records in `connectedpapers/` and declare their
operations in `connectedpapers/domain.go`; each one becomes a command, an HTTP
route, and an MCP tool at once.

## Serve it

The same operations are available over HTTP and as an MCP tool set for agents,
with no extra code:

```bash
cp serve --addr :7777    # GET /v1/page/<path>  returns NDJSON
cp mcp                   # speak MCP over stdio
```

## Use it as a resource-URI driver

`cp` registers a `connectedpapers` domain the way a program registers a
database driver with `database/sql`. A host enables it with one blank import:

```go
import _ "github.com/tamnd/connectedpapers-cli/connectedpapers"
```

Then [ant](https://github.com/tamnd/ant) (or any program that links the package)
dereferences `connectedpapers://` URIs without knowing anything about connectedpapers:

```bash
ant get connectedpapers://page/<path>   # fetch the record
ant cat connectedpapers://page/<path>   # just the body text
ant ls  connectedpapers://page/<path>   # the pages it links to, each addressable
ant url connectedpapers://page/<path>   # the live https URL
```

## Development

```
cmd/cp/   thin main: hands cli.NewApp to kit.Run
cli/                 assembles the kit App from the connectedpapers domain
connectedpapers/                the library: HTTP client, data models, and domain.go (the driver)
docs/                tago documentation site
```

```bash
make build      # ./bin/cp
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
