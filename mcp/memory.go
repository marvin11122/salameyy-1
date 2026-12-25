package main

// Persistent associative memory for the MCP server (same JSONL format as the
// main CLI: .salamey/memory.jsonl, 64-dim hashed bag-of-words embeddings).

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

const mcpMemDim = 64

type memEntry struct {
	Time  string  `json:"time"`
	Kind  string  `json:"kind"`
	Text  string  `json:"text"`
	Score float64 `json:"score,omitempty"`
}

func mcpTokens(s string) []string {
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var out []string
	for _, t := range f {
		if len([]rune(t)) >= 2 {
			out = append(out, t)
		}
	}
	return out
}

func mcpHash(w string) uint64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(w); i++ {
		h ^= uint64(w[i])
		h *= 1099511628211
	}
	return h
}

func mcpEmbed(text string) []float64 {
	v := make([]float64, mcpMemDim)
	for _, tok := range mcpTokens(text) {
		h := mcpHash(tok)
		sign := 1.0
		if (h>>8)&1 == 1 {
			sign = -1
		}
		v[int(h%mcpMemDim)] += sign
	}
	var n float64
	for _, x := range v {
		n += x * x
	}
	if n > 0 {
		r := math.Sqrt(n)
		for i := range v {
			v[i] /= r
		}
	}
	return v
}

func mcpCos(a, b []float64) float64 {
	var s float64
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

func mcpMemoryFile(root string) string { return filepath.Join(root, ".salamey", "memory.jsonl") }

func mcpLoadMemory(root string) []memEntry {
	f, err := os.Open(mcpMemoryFile(root))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []memEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 256*1024), 8<<20)
	for sc.Scan() {
		var e memEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

func mcpRemember(root, kind, text string) string {
	if kind == "" {
		kind = "note"
	}
	e := memEntry{Time: time.Now().UTC().Format(time.RFC3339), Kind: kind, Text: strings.TrimSpace(text)}
	if err := os.MkdirAll(filepath.Dir(mcpMemoryFile(root)), 0o755); err != nil {
		return "ERROR: " + err.Error()
	}
	f, err := os.OpenFile(mcpMemoryFile(root), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return "ERROR: " + err.Error()
	}
	defer f.Close()
	b, _ := json.Marshal(e)
	if _, err := f.Write(append(b, '\n')); err != nil {
		return "ERROR: " + err.Error()
	}
	return "remembered [" + e.Kind + "] " + e.Text
}

func mcpRecall(root, query string, k int) string {
	if k <= 0 {
		k = 5
	}
	ents := mcpLoadMemory(root)
	if len(ents) == 0 {
		return "no memories yet"
	}
	qv := mcpEmbed(query)
	qt := map[string]bool{}
	for _, t := range mcpTokens(query) {
		qt[t] = true
	}
	now := time.Now().UTC()
	for i := range ents {
		sim := mcpCos(qv, mcpEmbed(ents[i].Text))
		et := mcpTokens(ents[i].Text)
		lex := 0.0
		for _, t := range et {
			if qt[t] {
				lex += 1.0 / math.Sqrt(float64(len(et)+1))
			}
		}
		rec := 0.0
		if t, err := time.Parse(time.RFC3339, ents[i].Time); err == nil {
			rec = 1.0 / (1.0 + now.Sub(t).Hours()/24/30)
		}
		ents[i].Score = 0.65*sim + 0.30*lex + 0.05*rec
	}
	sort.SliceStable(ents, func(i, j int) bool { return ents[i].Score > ents[j].Score })
	if len(ents) > k {
		ents = ents[:k]
	}
	var sb strings.Builder
	for _, e := range ents {
		sb.WriteString(strings.TrimSpace(e.Time + " [" + e.Kind + "] " + e.Text))
		sb.WriteString("\n")
	}
	return sb.String()
}
