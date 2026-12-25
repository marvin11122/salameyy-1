package main

// MEMORY — persistent, dependency-free associative memory.
// Entries live in <project>/.salamey/memory.jsonl (one JSON object per line).
// Retrieval = cosine similarity over a deterministic 64-dim hashed
// bag-of-words embedding + lexical bonus + gentle recency decay.
// No network, no model, no randomness: same query => same ranking.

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

const memDim = 64

type MemoryEntry struct {
	Time  string  `json:"time"`
	Kind  string  `json:"kind"`
	Text  string  `json:"text"`
	Score float64 `json:"score,omitempty"`
}

func memoryFile(root string) string {
	return filepath.Join(root, ".salamey", "memory.jsonl")
}

func tokenize(s string) []string {
	f := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := f[:0]
	for _, t := range f {
		if len([]rune(t)) >= 2 && !stopwords[t] {
			out = append(out, t)
		}
	}
	return out
}

var stopwords = map[string]bool{
	"der": true, "die": true, "das": true, "und": true, "the": true, "and": true, "for": true, "with": true,
	"ist": true, "ein": true, "eine": true, "to": true, "of": true, "in": true, "on": true, "a": true, "is": true,
	"ich": true, "du": true, "es": true, "wir": true, "it": true, "that": true, "this": true, "bei": true, "mit": true,
}

func hashWord(w string) uint64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(w); i++ {
		h ^= uint64(w[i])
		h *= 1099511628211
	}
	return h
}

// Embed maps text into a signed hashing vector of length memDim.
func Embed(text string) []float64 {
	v := make([]float64, memDim)
	for _, tok := range tokenize(text) {
		h := hashWord(tok)
		idx := int(h % memDim)
		sign := 1.0
		if (h>>8)&1 == 1 {
			sign = -1
		}
		v[idx] += sign
	}
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	if norm > 0 {
		n := math.Sqrt(norm)
		for i := range v {
			v[i] /= n
		}
	}
	return v
}

func cosine(a, b []float64) float64 {
	var s float64
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

func Remember(root, kind, text string) (MemoryEntry, error) {
	if kind == "" {
		kind = "note"
	}
	e := MemoryEntry{Time: time.Now().UTC().Format(time.RFC3339), Kind: kind, Text: strings.TrimSpace(text)}
	f := memoryFile(root)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return e, err
	}
	fh, err := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return e, err
	}
	defer fh.Close()
	b, _ := json.Marshal(e)
	_, err = fh.Write(append(b, '\n'))
	return e, err
}

func LoadMemory(root string) []MemoryEntry {
	f, err := os.Open(memoryFile(root))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []MemoryEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 256*1024), 8<<20)
	for sc.Scan() {
		var e MemoryEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

func Recall(root, query string, k int) []MemoryEntry {
	if k <= 0 {
		k = 5
	}
	ents := LoadMemory(root)
	if len(ents) == 0 {
		return nil
	}
	qv := Embed(query)
	qtoks := map[string]bool{}
	for _, t := range tokenize(query) {
		qtoks[t] = true
	}
	now := time.Now().UTC()
	for i := range ents {
		sim := cosine(qv, Embed(ents[i].Text))
		lex := 0.0
		et := tokenize(ents[i].Text)
		for _, t := range et {
			if qtoks[t] {
				lex += 1.0 / math.Sqrt(float64(len(et)+1))
			}
		}
		rec := 0.0
		if t, err := time.Parse(time.RFC3339, ents[i].Time); err == nil {
			days := now.Sub(t).Hours() / 24
			rec = 1.0 / (1.0 + days/30.0)
		}
		ents[i].Score = 0.65*sim + 0.30*lex + 0.05*rec
	}
	sort.SliceStable(ents, func(i, j int) bool {
		if ents[i].Score != ents[j].Score {
			return ents[i].Score > ents[j].Score
		}
		return ents[i].Time > ents[j].Time
	})
	if len(ents) > k {
		ents = ents[:k]
	}
	return ents
}
