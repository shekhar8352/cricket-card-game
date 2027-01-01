package store

import "testing"

func TestPublicName(t *testing.T) {
	for name, want := range map[string]string{
		"asha":                          "asha",
		"asha@example.com":              "asha",
		"asha.k+cards@mail.example.com": "asha.k+cards",
		"asha@münchen.de":               "asha",
		"Asha asha@example.com":         "Asha asha",
		"asha@example.com's Cup":        "asha's Cup",
		"a@b.com vs c@d.org":            "a vs c",
		"a@b.com@c.com":                 "a",
		"asha@example.com.":             "asha.",
		// Not addresses.
		"@asha":     "@asha",
		"asha@home": "asha@home",
		"a @ b.c":   "a @ b.c",
		"@b.com":    "@b.com",
		"":          "",
	} {
		if got := PublicName(name); got != want {
			t.Errorf("%q shows as %q, want %q", name, got, want)
		}
	}
}
