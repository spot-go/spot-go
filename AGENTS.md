# Agent instructions

## Go toolchain

Always use [mise](https://mise.jdx.dev) to run Go. The Go version is pinned in `mise.toml`.

- Install the pinned version with `mise install`. If mise says the config file is not trusted, run `mise trust` first.
- Run every Go command through `mise exec --`, for example:
  - `mise exec -- go build ./...`
  - `mise exec -- go vet ./...`
  - `mise exec -- go test ./...`
  - `mise exec -- go mod tidy`
- Do not call the `go` binary found on `PATH` directly. It can be a different version from the one in `mise.toml`, or point to a mismatched `GOROOT`.
- To change the Go version, update `mise.toml`, the `go` line in `go.mod`, `go.work` and `docs/go.mod`, and the Go requirements in `README.md` (in [go install](README.md#go-install) and [Running](README.md#running)) and in the documentation site (`docs/content/docs/installation.md` and `docs/content/docs/development/_index.md`) together. The release workflows read the version from `go.mod`.
- If the new Go needs a newer macOS, also update `MACOSX_DEPLOYMENT_TARGET` in `.goreleaser.yaml`, the `minos` check in `.github/workflows/release-check.yml` and the macOS version in the README's Requirements and in the documentation site (`docs/content/docs/_index.md` and `installation.md`). Go's linker has the oldest macOS it supports in `src/cmd/link/internal/ld/macho.go` (`macOS = macVersionFlag{...}`).

## Documentation

The README and the documentation site, in `docs/` (Hugo with the Hextra theme, published on GitHub Pages by `.github/workflows/docs.yml`), both document spot-go. When a change alters what one of them says, such as a key, a command, a flag or how to install spot-go, update both in the same change. The site's pages are in `docs/content/docs`, one per subject, in the order of their `weight`. The README starts with a Contents list of its `##` and `###` sections: add, rename or remove a section there too.

- Build the site with `hugo build` in `docs/`, or preview it with `hugo server`. Hugo fetches the theme with Go: `hugo mod get -u github.com/imfing/hextra` updates it.
- Link from one page to another with its path from the site's root, such as `[Devices](/docs/player/devices)`: Hextra turns it into the address on Pages.
