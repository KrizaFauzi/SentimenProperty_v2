package hf

import (
	"net/url"
	"regexp"
	"strings"
)

// Aturan sama dengan checkHfLink di frontend/src/lib/features/models/hf.ts (tanpa cek duplikat).
var (
	hosts = map[string]bool{"huggingface.co": true, "hf.co": true}
	// Segmen pertama yang bukan pemilik model (halaman situs Hugging Face).
	reserved = map[string]bool{
		"datasets": true, "spaces": true, "docs": true, "blog": true, "models": true, "organizations": true,
		"settings": true, "collections": true, "papers": true, "tasks": true, "learn": true, "join": true,
		"login": true, "pricing": true, "api": true,
	}
	part      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	shortForm = regexp.MustCompile(`^[^/.:]+/[^/]+$`)
	hasScheme = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
)

// maxRepo adalah batas panjang id repo Hugging Face.
const maxRepo = 96

// ParseLink mengambil `pemilik/nama` dari link model Hugging Face (`https://huggingface.co/…`,
// `hf.co/…`, tanpa skema, atau `pemilik/nama` saja). Ekor link (`/tree/main`, query, hash) dibuang.
func ParseLink(link string) (string, bool) {
	text := strings.TrimSpace(link)
	if text == "" {
		return "", false
	}
	var parts []string
	if shortForm.MatchString(text) {
		parts = strings.Split(text, "/")
	} else {
		if !hasScheme.MatchString(text) {
			text = "https://" + text
		}
		u, err := url.Parse(text)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return "", false
		}
		host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		if !hosts[host] {
			return "", false
		}
		for _, p := range strings.Split(u.Path, "/") {
			if p != "" {
				parts = append(parts, p)
			}
		}
		if len(parts) > 0 && reserved[parts[0]] {
			return "", false
		}
	}
	if len(parts) < 2 || !part.MatchString(parts[0]) || !part.MatchString(parts[1]) {
		return "", false
	}
	repo := parts[0] + "/" + parts[1]
	if len(repo) > maxRepo {
		return "", false
	}
	return repo, true
}
