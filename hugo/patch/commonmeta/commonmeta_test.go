package commonmeta

import (
	"html/template"
	"strings"
	"testing"
)

func work() map[string]any {
	return map[string]any{
		"id":    "https://doi.org/10.5555/abc",
		"type":  "BlogPost",
		"title": "Cats & <script>dogs</script>",
		"url":   "https://example.org/posts/cats/",
		"contributors": []any{map[string]any{
			"type":   "Person",
			"person": map[string]any{"given_name": "Jane", "family_name": "Doe"},
			"roles":  []string{"Author"},
		}},
		"container":      map[string]any{"type": "Blog", "title": "A Blog"},
		"date_published": "2026-08-05",
	}
}

func TestConvert(t *testing.T) {
	for _, tt := range []struct {
		format string
		want   []string
	}{
		{"bibtex", []string{"@article{10.5555/abc,", "author = {Doe, Jane}", "journal = {A Blog}", "year = {2026}"}},
		{"citation", []string{"Doe, J. (2026, August 5).", `<a href="https://doi.org/10.5555/abc">`}},
		{"csl", []string{`"DOI":"10.5555/abc"`, `"family":"Doe"`}},
		{"ris", []string{"TY  - BLOG", "AU  - Doe, Jane"}},
		{"schemaorg", []string{`"@type":"BlogPosting"`, `"familyName":"Doe"`}},
	} {
		t.Run(tt.format, func(t *testing.T) {
			got, err := (&Namespace{}).Convert(tt.format, work())
			if err != nil {
				t.Fatal(err)
			}
			var s string
			switch v := got.(type) {
			case string:
				s = v
			case template.HTML:
				s = string(v)
				if tt.format != "citation" {
					t.Errorf("%s is marked as safe HTML", tt.format)
				}
				if strings.Contains(s, "<script") {
					t.Errorf("unescaped HTML in %s", s)
				}
			}
			for _, w := range tt.want {
				if !strings.Contains(s, w) {
					t.Errorf("no %q in:\n%s", w, s)
				}
			}
		})
	}
}

func TestConvertCitationOptions(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options map[string]any
		want    string
	}{
		{"style", map[string]any{"style": "modern-language-association"}, "Doe, Jane. “Cats"},
		{"dependent style", map[string]any{"style": "vancouver-nlm"}, "Doe J. Cats"},
		{"locale", map[string]any{"style": "modern-language-association", "locale": "en-GB"}, "Doe, Jane. ‘Cats"},
		{"none", map[string]any{}, "Doe, J. (2026, August 5)."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := (&Namespace{}).Convert("citation", work(), tt.options)
			if err != nil {
				t.Fatal(err)
			}
			if s := string(got.(template.HTML)); !strings.Contains(s, tt.want) {
				t.Errorf("no %q in:\n%s", tt.want, s)
			}
		})
	}
}

func TestConvertOptionErrors(t *testing.T) {
	apa := map[string]any{"style": "apa"}
	for _, tt := range []struct {
		name, format string
		options      []map[string]any
		want         string
	}{
		{"unknown style", "citation", []map[string]any{{"style": "nope"}}, `unknown citation style "nope"`},
		{"unknown option", "citation", []map[string]any{{"styl": "apa"}}, `unknown option "styl"`},
		{"not a string", "citation", []map[string]any{{"style": 1}}, `option "style" is not a string`},
		{"format without options", "ris", []map[string]any{apa}, `format "ris" has no options`},
		{"two maps", "citation", []map[string]any{apa, apa}, "2 maps"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&Namespace{}).Convert(tt.format, work(), tt.options...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %v, want one with %q", err, tt.want)
			}
		})
	}
}

func TestConvertErrors(t *testing.T) {
	typo := work()
	typo["titel"] = "x"
	for _, tt := range []struct {
		name, format string
		metadata     any
		want         string
	}{
		{"unknown format", "marc", work(), `unknown format "marc"`},
		{"unknown key", "bibtex", typo, "titel"},
		{"not a map", "bibtex", "x", "commonmeta.Convert"},
		{"no metadata", "bibtex", map[string]any{}, "no metadata"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := (&Namespace{}).Convert(tt.format, tt.metadata)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %v, want one with %q", err, tt.want)
			}
		})
	}
}

func TestEncodeDOIInvalidPrefix(t *testing.T) {
	for _, prefix := range []string{"", "front-matter", "10.53731/abc", "https://doi.org/10.53731"} {
		if got, err := (&Namespace{}).EncodeDOI(prefix); err == nil {
			t.Errorf("EncodeDOI(%q) = %q, want an error", prefix, got)
		}
	}
}
