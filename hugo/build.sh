#!/bin/sh
# Builds Hugo with goldmark-citeproc: Hugo's own main package, compiled
# against a copy of Hugo's module that adds patch/citations.go to its
# markup/goldmark package and applies patch/convert.go.patch. There is no
# fork: Hugo comes from the module proxy at the version in go.mod.
#
# Usage: ./build.sh [output]   (default: ./bin/hugo)
set -eu

cd "$(dirname "$0")"
out=${1:-bin/hugo}
case $out in /*) ;; *) out=$PWD/$out ;; esac

go mod download github.com/gohugoio/hugo
hugo_dir=$(go list -m -f '{{.Dir}}' github.com/gohugoio/hugo)

work=$(mktemp -d)
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT

# A patched copy of Hugo's module (the module cache is read-only, and Go
# won't overlay files in it). git apply, which works outside a repository
# and is on more systems than patch, fails loudly if convert.go.patch no
# longer applies to a newer Hugo.
cp -R "$hugo_dir" "$work/hugo"
chmod -R u+w "$work/hugo"
(cd "$work/hugo" && git apply "$OLDPWD/patch/convert.go.patch")
cp patch/citations.go "$work/hugo/markup/goldmark/citations.go"

# Build against the copy, without changing go.mod.
cp go.mod "$work/go.mod"
cp go.sum "$work/go.sum"
go mod edit -modfile="$work/go.mod" -replace "github.com/gohugoio/hugo=$work/hugo"

mkdir -p "$(dirname "$out")"
CGO_ENABLED=0 go build -trimpath -modfile="$work/go.mod" -o "$out" .
echo "built $out"
