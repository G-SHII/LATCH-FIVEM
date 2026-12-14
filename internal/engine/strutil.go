package engine

import (
	"encoding/base64"
	"encoding/hex"
	"math"
	"strings"
)

// decodeCandidates versucht, einen konstanten String als Hex oder Base64 zu
// lesen. Zurück kommen nur Ergebnisse, die wie lesbarer Text aussehen.
func decodeCandidates(s string) []string {
	var out []string
	if len(s) < 4 || len(s) > 8192 {
		return nil
	}
	if len(s)%2 == 0 && isHexString(s) {
		if b, err := hex.DecodeString(s); err == nil && printable(b) {
			out = append(out, string(b))
		}
	}
	if isBase64String(s) {
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			if b, err := enc.DecodeString(s); err == nil && len(b) >= 3 && printable(b) {
				out = append(out, string(b))
				break
			}
		}
	}
	return out
}

func isHexString(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return len(s) > 0
}

func isBase64String(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '+' || c == '/' || c == '=' || c == '-' || c == '_') {
			return false
		}
	}
	return len(s) > 0
}

func printable(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c == '\n' || c == '\r' || c == '\t' {
			continue
		}
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

func reverseString(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

// entropy berechnet die Shannon-Entropie in Bit je Byte.
func entropy(s string) float64 {
	if len(s) == 0 {
		return 0
	}
	var counts [256]int
	for i := 0; i < len(s); i++ {
		counts[s[i]]++
	}
	n := float64(len(s))
	h := 0.0
	for _, c := range counts {
		if c > 0 {
			p := float64(c) / n
			h -= p * math.Log2(p)
		}
	}
	return h
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

func toSet(list []string, lower bool) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, s := range list {
		if lower {
			s = strings.ToLower(s)
		}
		m[s] = true
	}
	return m
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
