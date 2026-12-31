// Package commonmeta provides template functions for scholarly metadata,
// using https://github.com/front-matter/commonmeta. It is added to Hugo's tpl
// directory by ../../build.sh.
package commonmeta

import (
	"encoding/json/v2"
	"fmt"
	"html/template"

	"github.com/front-matter/commonmeta/bibtex"
	"github.com/front-matter/commonmeta/citation"
	"github.com/front-matter/commonmeta/commonmeta"
	"github.com/front-matter/commonmeta/csl"
	"github.com/front-matter/commonmeta/doiutils"
	"github.com/front-matter/commonmeta/ris"
	"github.com/front-matter/commonmeta/schemaorg"
)

// Namespace provides the template functions in "commonmeta".
type Namespace struct{}

// EncodeDOI returns a new random DOI with the given prefix, as URL. It asks
// doi.org whether the DOI is registered already, so use it in archetypes,
// not in templates that run in every build.
func (*Namespace) EncodeDOI(prefix string) (string, error) {
	if p, ok := doiutils.ValidatePrefix(prefix); !ok || p != prefix {
		return "", fmt.Errorf("commonmeta.EncodeDOI: %q is not a DOI prefix", prefix)
	}
	return doiutils.EncodeDOI(prefix), nil
}

// Convert returns the metadata of a work in another format: bibtex, citation
// (HTML, in APA style), csl, ris or schemaorg. The metadata is a map with the
// keys of the commonmeta schema (https://commonmeta.org). Unknown keys are
// errors, to find typos.
func (*Namespace) Convert(format string, metadata any) (any, error) {
	b, err := json.Marshal(metadata)
	if err != nil {
		return nil, fmt.Errorf("commonmeta.Convert: %w", err)
	}
	var data commonmeta.Data
	if err := json.Unmarshal(b, &data, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("commonmeta.Convert: %w", err)
	}
	var out []byte
	switch format {
	case "bibtex":
		out, err = bibtex.Write(data)
	case "citation":
		out, err = citation.Write(data, citation.Options{})
	case "csl":
		out, err = csl.Write(data)
	case "ris":
		out, err = ris.Write(data)
	case "schemaorg":
		out, err = schemaorg.Write(data)
	default:
		return nil, fmt.Errorf("commonmeta.Convert: unknown format %q", format)
	}
	if err != nil {
		return nil, fmt.Errorf("commonmeta.Convert to %s: %w", format, err)
	}
	if format == "citation" {
		// citeproc escapes the metadata.
		return template.HTML(out), nil
	}
	return string(out), nil
}
