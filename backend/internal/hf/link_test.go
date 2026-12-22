package hf

import (
	"strings"
	"testing"
)

func TestParseLink(t *testing.T) {
	ok := map[string]string{
		"https://huggingface.co/a/b":         "a/b",
		"hf.co/a/b/tree/main":                "a/b",
		"www.huggingface.co/a/b?x=1#y":       "a/b",
		"  a/b  ":                            "a/b",
		"http://huggingface.co/Org/Model.v2": "Org/Model.v2",
	}
	for in, want := range ok {
		got, valid := ParseLink(in)
		if !valid || got != want {
			t.Errorf("ParseLink(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	bad := []string{
		"", "https://github.com/a/b", "huggingface.co/datasets/a/b", "huggingface.co/spaces/a/b",
		"huggingface.co/docs/x", "ftp://huggingface.co/a/b", "a", "huggingface.co/a",
		"a/" + strings.Repeat("x", 96), "-a/b", "a/b c",
	}
	for _, in := range bad {
		if got, valid := ParseLink(in); valid {
			t.Errorf("ParseLink(%q) = %q, valid; want invalid", in, got)
		}
	}
}
