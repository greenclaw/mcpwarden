package core

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var plainKey = regexp.MustCompile(`^[A-Za-z0-9_$@-]+$`)

// fieldDiff lists what changed between two pinned objects, by path: "+ path: value" added,
// "- path: value" removed, and for changed text "~ path:" followed by the old text ("- ", removed
// span marked [-…-]) and the new text ("+ ", added span marked {+…+}), both in full.
func fieldDiff(a, b json.RawMessage) string {
	var va, vb any
	json.Unmarshal(a, &va)
	json.Unmarshal(b, &vb)
	var lines []string
	walk(va, vb, "", &lines)
	if len(lines) == 0 {
		return "    (no field differs: the pinned hash itself was edited or is corrupt)\n"
	}
	return "    " + strings.Join(lines, "\n    ") + "\n"
}

// fieldList shows every field of a new object as an added line.
func fieldList(obj json.RawMessage) string {
	var v any
	json.Unmarshal(obj, &v)
	var lines []string
	walk(map[string]any{}, v, "", &lines)
	return "    " + strings.Join(lines, "\n    ") + "\n"
}

func walk(a, b any, path string, out *[]string) {
	ma, okA := a.(map[string]any)
	mb, okB := b.(map[string]any)
	if okA && okB {
		keys := map[string]bool{}
		for k := range ma {
			keys[k] = true
		}
		for k := range mb {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			p := join(path, k)
			va, inA := ma[k]
			vb, inB := mb[k]
			switch {
			case !inA:
				*out = append(*out, "+ "+p+": "+compact(vb))
			case !inB:
				*out = append(*out, "- "+p+": "+compact(va))
			default:
				walk(va, vb, p, out)
			}
		}
		return
	}
	if compact(a) == compact(b) {
		return
	}
	sa, okA := a.(string)
	sb, okB := b.(string)
	if okA && okB {
		old, cur := wordDiff(sa, sb)
		*out = append(*out, "~ "+path+":", "  - "+old, "  + "+cur)
		return
	}
	*out = append(*out, "- "+path+": "+compact(a), "+ "+path+": "+compact(b))
}

// join quotes a key the server chose unless it is a plain identifier: a newline or escape in
// a key must not forge diff lines or reach the terminal.
func join(path, key string) string {
	if !plainKey.MatchString(key) {
		key = strconv.Quote(key)
	}
	if path == "" {
		return key
	}
	return path + "." + key
}

func compact(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}

// wordDiff returns both texts in full: the old one with the removed span marked [-…-],
// the new one with the added span marked {+…+}.
func wordDiff(a, b string) (string, string) {
	ra, rb := []rune(a), []rune(b)
	p := 0
	for p < len(ra) && p < len(rb) && ra[p] == rb[p] {
		p++
	}
	s := 0
	for s < len(ra)-p && s < len(rb)-p && ra[len(ra)-1-s] == rb[len(rb)-1-s] {
		s++
	}
	return markSpan(ra, p, s, "[-", "-]"), markSpan(rb, p, s, "{+", "+}")
}

// markSpan quotes r and wraps everything between the shared prefix (p runes) and suffix (s runes).
func markSpan(r []rune, p, s int, open, closing string) string {
	mid := string(r[p : len(r)-s])
	if mid != "" {
		mid = open + mid + closing
	}
	return strings.ReplaceAll(`"`+string(r[:p])+mid+string(r[len(r)-s:])+`"`, "\n", `\n`)
}
