// Command hugo is Hugo with Pandoc-style citations (goldmark-citeproc).
//
// It is Hugo's own main package; build.sh compiles it against a copy of
// Hugo's module with patch/citations.go added to its markup/goldmark
// package and patch/convert.go.patch applied. See README.md.
package main

import (
	"log"
	"os"

	"github.com/gohugoio/hugo/commands"
	"github.com/gohugoio/hugo/common/herrors"
	"github.com/gohugoio/hugo/common/loggers"
)

func main() {
	log.SetFlags(0)
	err := commands.Execute(os.Args[1:])
	if err != nil {
		for _, e := range herrors.Errors(err) {
			loggers.Log().Errorf("%s", e)
		}
		os.Exit(1)
	}
}
