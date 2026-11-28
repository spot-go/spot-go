#!/bin/sh
# Writes the shell completion scripts of spot-go to completions/, for the
# release archives and packages: GoReleaser runs it before it builds (see
# .goreleaser.yaml).

set -eu

cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

go build -o "$tmp/spot-go" .
rm -rf completions
mkdir completions
for shell in bash zsh fish; do
	"$tmp/spot-go" completion "$shell" > "completions/spot-go.$shell"
done
