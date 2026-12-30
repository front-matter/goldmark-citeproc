package citation

import "testing"

func TestTrimFinalPeriod(t *testing.T) {
	for in, want := range map[string]string{
		"Doe, <i>Antelopes</i>, 5.": "Doe, <i>Antelopes</i>, 5",
		"Roe, “An Article.”":        "Roe, “An Article”",
		`<a href="#x">Doe, 5.</a>`:  `<a href="#x">Doe, 5</a>`,
		"Doe, <i>Antelopes</i>":     "Doe, <i>Antelopes</i>",
		"Doe, 5<br>":                "Doe, 5<br>",
		"":                          "",
		"broken>":                   "broken>",
		"Roe, ‘Quoted.’</span>":     "Roe, ‘Quoted’</span>",
	} {
		if got := trimFinalPeriod(in); got != want {
			t.Errorf("trimFinalPeriod(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCapitalizeFirst(t *testing.T) {
	for in, want := range map[string]string{
		"see Doe":                "See Doe",
		`<a href="#x">ibid.</a>`: `<a href="#x">Ibid.</a>`,
		"élan":                   "Élan",
		"Doe":                    "Doe",
		"“quoted”":               "“quoted”",
		"&amp;c":                 "&amp;c",
		"":                       "",
		"<i>":                    "<i>",
	} {
		if got := capitalizeFirst(in); got != want {
			t.Errorf("capitalizeFirst(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAffixRichText(t *testing.T) {
	for in, want := range map[string]string{
		"":                "",
		"  ":              " ",
		"see ":            "see ",
		"\nsee\n":         " see ",
		", *my* emphasis": ", <i>my</i> emphasis",
		"***both***":      "<i><b>both</b></i>",
		"a\n\nb":          "a b",
		`a \_b\_ &amp; c`: "a _b_ & c",
		"<sup>2</sup> x":  "<sup>2</sup> x",
		"![alt](i.png)":   "alt",
	} {
		h := &placeholders{}
		if got := affixRichText(in, h); got != want {
			t.Errorf("affixRichText(%q) = %q, want %q", in, got, want)
		}
	}
	h := &placeholders{}
	got := h.expand(affixRichText("`x` y", h))
	if got != "<code>x</code> y" {
		t.Errorf("code = %q", got)
	}
	if (*placeholders)(nil).expand("a") != "a" {
		t.Error("nil placeholders")
	}
}
