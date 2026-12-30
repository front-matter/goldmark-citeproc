package citation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/front-matter/citeproc"
	"go.yaml.in/yaml/v3"
)

// ParseYAML reads references in CSL YAML, Pandoc's YAML form of CSL-JSON: a
// list of references, or a mapping with the list under "references".
//
// As in Pandoc, text fields are Markdown ("title: The *E. coli* genome").
// Emphasis, superscripts, subscripts, small caps and nocase spans are
// kept; of code, links and other spans only the text is. Dates may be
// strings ("2020-03-04", "2019/2020", "2013~"), mappings with year, month,
// day and season, a list of two of these for a range, or as in CSL-JSON.
//
// Use citeproc.MergeItems to combine the result with other items.
func ParseYAML(r io.Reader) (*citeproc.Items, error) {
	var doc yaml.Node
	if err := yaml.NewDecoder(r).Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return emptyItems()
		}
		return nil, fmt.Errorf("reading CSL YAML: %w", err)
	}
	list := doc.Content[0]
	if list.Kind == yaml.MappingNode {
		m := list
		list = nil
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == "references" {
				list = m.Content[i+1]
			}
		}
	}
	if list != nil && list.Kind == yaml.AliasNode {
		list = list.Alias
	}
	if list == nil || list.Kind != yaml.SequenceNode {
		return nil, errors.New("reading CSL YAML: no list of references")
	}
	// Scalars are text as written: a title 1.10 is not the number 1.1, and
	// 2020-03-04 not a time.
	textScalars(&doc)
	var refs []any
	if err := list.Decode(&refs); err != nil {
		return nil, fmt.Errorf("reading CSL YAML: %w", err)
	}
	return parseReferences(refs, func(i int) int { return list.Content[i].Line })
}

// textScalars makes the scalars of n strings, except null.
func textScalars(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		if tag := n.ShortTag(); tag != "!!null" && tag != "!!merge" {
			n.Tag = "!!str"
		}
	}
	for _, c := range n.Content {
		textScalars(c)
	}
}

// ParseReferences reads references that are already decoded, such as
// Pandoc's inline "references" in a document's front matter: a list of
// mappings with the fields that ParseYAML reads. Field names may be in
// lower case ("doi"), as programs that normalize front matter leave them.
func ParseReferences(refs any) (*citeproc.Items, error) {
	if refs == nil {
		return emptyItems()
	}
	list, ok := plainValue(refs).([]any)
	if !ok {
		return nil, fmt.Errorf("references: got %T, not a list", refs)
	}
	return parseReferences(list, nil)
}

// parseReferences converts references to CSL-JSON and parses it. line
// returns the line of a reference, for warnings; nil if unknown.
func parseReferences(refs []any, line func(int) int) (*citeproc.Items, error) {
	items := make([]map[string]any, len(refs))
	for i, r := range refs {
		m, ok := plainValue(r).(map[string]any)
		if !ok {
			return nil, fmt.Errorf("references: item %d is not a mapping", i)
		}
		items[i] = referenceJSON(m)
	}
	data, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("references: %w", err)
	}
	set, err := citeproc.ParseItems(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("references: %w", err)
	}
	for _, w := range set.Warnings() {
		w.Line = 0 // of the JSON
		if line != nil && w.Index < len(refs) {
			w.Line = line(w.Index)
		}
	}
	return set, nil
}

// fieldNames maps the CSL variables that are not in lower case, and
// citeproc's aliases, from their lower-case form.
var fieldNames = map[string]string{
	"doi": "DOI", "url": "URL", "isbn": "ISBN", "issn": "ISSN", "pmid": "PMID", "pmcid": "PMCID",
	"journalabbreviation": "journalAbbreviation", "shorttitle": "shortTitle",
}

func fieldSet(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	// dateFields and nameFields are CSL's date and name variables.
	dateFields = fieldSet("accessed", "available-date", "event-date", "issued", "original-date", "submitted")
	nameFields = fieldSet("author", "chair", "collection-editor", "compiler", "composer", "container-author",
		"contributor", "curator", "director", "editor", "editorial-director", "editor-translator",
		"executive-producer", "guest", "host", "illustrator", "interviewer", "narrator", "organizer",
		"original-author", "performer", "producer", "recipient", "reviewed-author", "script-writer",
		"series-creator", "translator")
	// verbatimFields are not Markdown: "_" and "*" are part of an
	// identifier, and note has Zotero's "key: value" lines.
	verbatimFields = fieldSet("id", "type", "citation-key", "DOI", "URL", "ISBN", "ISSN", "PMID", "PMCID",
		"language", "note", "custom")
)

// referenceJSON converts a reference to a CSL-JSON item.
func referenceJSON(ref map[string]any) map[string]any {
	item := make(map[string]any, len(ref))
	for k, v := range ref {
		name, renamed := fieldNames[k]
		if !renamed {
			name = k
		} else if _, both := ref[name]; both {
			continue
		}
		switch {
		case v == nil:
		case dateFields[name]:
			item[name] = dateJSON(v)
		case nameFields[name]:
			item[name] = namesJSON(v)
		case verbatimFields[name]:
			item[name] = v
		default:
			item[name] = textJSON(v)
		}
	}
	return item
}

// textJSON converts the Markdown of a text field to CSL rich text. A list,
// such as of keywords, is joined with commas.
func textJSON(v any) any {
	switch v := v.(type) {
	case string:
		return affixRichText(v, nil)
	case []any:
		var parts []string
		for _, e := range v {
			if s, ok := e.(string); ok {
				parts = append(parts, affixRichText(s, nil))
			}
		}
		return strings.Join(parts, ", ")
	}
	return v
}

var richTagRe = regexp.MustCompile(`</?(?:i|b|sup|sub|span)(?: [^>]*)?>`)

// namesJSON converts names: a list or a single one, each a mapping or a
// string, the literal name. Names have no formatting in CSL.
func namesJSON(v any) any {
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	names := make([]any, 0, len(list))
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			m = map[string]any{"literal": e}
		}
		name := make(map[string]any, len(m))
		for k, part := range m {
			if s, ok := part.(string); ok {
				part = richTagRe.ReplaceAllString(affixRichText(s, nil), "")
			}
			name[k] = part
		}
		names = append(names, name)
	}
	return names
}

// dateJSON converts a date: a string, a mapping, or a list of one or two of
// these.
func dateJSON(v any) any {
	switch v := v.(type) {
	case string:
		return map[string]any{"raw": v}
	case map[string]any:
		if _, ok := v["year"]; !ok {
			if s, ok := v["literal"].(string); ok {
				v["literal"] = richTagRe.ReplaceAllString(affixRichText(s, nil), "")
			}
			return v // CSL-JSON
		}
		date := map[string]any{"date-parts": []any{dateParts(v)}}
		for _, k := range []string{"season", "circa"} {
			if x, ok := v[k]; ok {
				date[k] = x
			}
		}
		return date
	case []any:
		var parts []any
		for _, e := range v {
			if m, ok := e.(map[string]any); ok && m["year"] != nil {
				parts = append(parts, dateParts(m))
			} else if s, ok := e.(string); ok {
				parts = append(parts, []any{s})
			}
		}
		return map[string]any{"date-parts": parts}
	}
	return v
}

// dateParts returns the year, month and day of m, as far as they go.
func dateParts(m map[string]any) []any {
	var parts []any
	for _, k := range []string{"year", "month", "day"} {
		if m[k] == nil {
			break
		}
		parts = append(parts, m[k])
	}
	return parts
}

// plainValue converts decoded front matter to strings, bools, []any and
// map[string]any, whatever types its decoder uses for them. Dates and
// numbers become text.
func plainValue(v any) any {
	switch v := v.(type) {
	case nil:
		return nil
	case string, bool:
		return v
	case time.Time:
		return v.Format(time.DateOnly)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map:
		m := make(map[string]any, rv.Len())
		for it := rv.MapRange(); it.Next(); {
			m[fmt.Sprint(it.Key().Interface())] = plainValue(it.Value().Interface())
		}
		return m
	case reflect.Slice, reflect.Array:
		list := make([]any, rv.Len())
		for i := range list {
			list[i] = plainValue(rv.Index(i).Interface())
		}
		return list
	}
	return fmt.Sprint(v) // integers, and date types such as TOML's
}
