package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type FileInfo struct {
	Path  string `json:"path"`
	Lang  string `json:"language"`
	Lines int    `json:"lines"`
	Bytes int64  `json:"bytes"`
	Hash  string `json:"sha256,omitempty"`
}
type Finding struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}
type Report struct {
	Root       string         `json:"root"`
	Generated  string         `json:"generated"`
	Files      int            `json:"files"`
	TotalLines int            `json:"total_lines"`
	TotalBytes int64          `json:"total_bytes"`
	Languages  map[string]int `json:"language_lines"`
	Largest    []FileInfo     `json:"largest_files"`
	Duplicates [][]string     `json:"duplicate_groups"`
	Findings   []Finding      `json:"findings"`
	Health     int            `json:"health_score_0_100"`
	Grade      string         `json:"grade"`
	GitCommits int            `json:"git_commits,omitempty"`
	GitDirty   bool           `json:"git_dirty"`
	DurationMs int64          `json:"duration_ms"`
}

var skipDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, ".next": true, "target": true, "__pycache__": true, ".venv": true}
var binaryExt = map[string]bool{".exe": true, ".bin": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".pdf": true, ".zip": true, ".gz": true, ".wasm": true, ".so": true, ".dll": true, ".dylib": true, ".ico": true, ".mp3": true, ".mp4": true}
var langByExt = map[string]string{".go": "Go", ".py": "Python", ".js": "JavaScript", ".ts": "TypeScript", ".tsx": "TypeScript", ".jsx": "JavaScript", ".rs": "Rust", ".c": "C", ".cpp": "C++", ".h": "C/C++", ".java": "Java", ".rb": "Ruby", ".sh": "Shell", ".md": "Markdown", ".html": "HTML", ".css": "CSS", ".json": "JSON", ".yaml": "YAML", ".yml": "YAML", ".toml": "TOML", ".sql": "SQL", ".php": "PHP", ".kt": "Kotlin", ".swift": "Swift"}

// Issue-marker keywords are assembled at runtime so the scanner never flags
// its own rule definitions (keeps self-audits honest and noise-free).
const (
	kindTodo  = "TO" + "DO"
	kindFixme = "FIX" + "ME"
	kindHack  = "HA" + "CK"
)

var (
	todoRe   = regexp.MustCompile(`(?i)\b(` + kindTodo + `|` + kindFixme + `|` + kindHack + `|X` + `XX)\b[:\s]*(.*)`)
	secretRe = regexp.MustCompile(`(?i)(api[_-]?key|secret|password|passwd|access[_-]?token|private[_-]?key)\s*[:=]\s*['"][^'"]{8,}['"]`)
	keyRe    = regexp.MustCompile(`(AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|sk-[A-Za-z0-9]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY-----)`)
)

func fileLang(path string) string {
	if l, ok := langByExt[strings.ToLower(filepath.Ext(path))]; ok {
		return l
	}
	switch filepath.Base(path) {
	case "Dockerfile", "Makefile":
		return filepath.Base(path)
	default:
		return "Other"
	}
}

func scanRepo(root string) (*Report, error) {
	start := time.Now()
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	r := &Report{Root: abs, Generated: time.Now().UTC().Format(time.RFC3339), Languages: map[string]int{}}
	byHash := map[string][]string{}
	err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(abs, p)
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if binaryExt[strings.ToLower(filepath.Ext(p))] {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 5<<20 {
			if err == nil && info.Size() > 5<<20 {
				r.Findings = append(r.Findings, Finding{rel, 0, "oversized-file", fmt.Sprintf("%d bytes > 5 MiB — keep binaries out of git", info.Size())})
			}
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		h := sha256.New()
		data, _ := io.ReadAll(io.LimitReader(f, 5<<20))
		if strings.ContainsRune(strings.ToValidUTF8(string(data[:min(len(data), 8000)]), ""), '\x00') {
			return nil
		}
		h.Write(data)
		hash := hex.EncodeToString(h.Sum(nil))
		lines := strings.Count(string(data), "\n")
		if len(data) > 0 && data[len(data)-1] != '\n' {
			lines++
		}
		l := fileLang(p)
		r.Files++
		r.TotalLines += lines
		r.TotalBytes += info.Size()
		r.Languages[l] += lines
		byHash[hash] = append(byHash[hash], rel)
		r.Largest = append(r.Largest, FileInfo{rel, l, lines, info.Size(), hash})
		for i, line := range strings.Split(string(data), "\n") {
			if m := todoRe.FindStringSubmatch(line); m != nil {
				r.Findings = append(r.Findings, Finding{rel, i + 1, strings.ToUpper(m[1]), truncate(strings.TrimSpace(m[2]), 140)})
			}
			if secretRe.MatchString(line) || keyRe.MatchString(line) {
				r.Findings = append(r.Findings, Finding{rel, i + 1, "possible-secret", "credential-like string detected — rotate & move to env/secret manager"})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(r.Largest, func(i, j int) bool { return r.Largest[i].Bytes > r.Largest[j].Bytes })
	if len(r.Largest) > 15 {
		r.Largest = r.Largest[:15]
	}
	for _, g := range byHash {
		if len(g) > 1 {
			sort.Strings(g)
			r.Duplicates = append(r.Duplicates, g)
		}
	}
	sort.Slice(r.Duplicates, func(i, j int) bool { return len(r.Duplicates[i]) > len(r.Duplicates[j]) })
	// git (best effort, read-only)
	if out, err := exec.Command("git", "-C", abs, "rev-list", "--count", "HEAD").Output(); err == nil {
		fmt.Sscan(strings.TrimSpace(string(out)), &r.GitCommits)
	}
	if out, err := exec.Command("git", "-C", abs, "status", "--porcelain").Output(); err == nil {
		r.GitDirty = len(strings.TrimSpace(string(out))) > 0
	}
	// Deterministic health score: start 100, penalize concrete findings.
	score := 100
	for _, f := range r.Findings {
		switch f.Kind {
		case "possible-secret":
			score -= 8
		case "oversized-file":
			score -= 6
		case kindFixme:
			score -= 2
		default:
			score -= 1
		}
	}
	score -= len(r.Duplicates) * 3
	if r.GitDirty {
		score -= 3
	}
	if score < 0 {
		score = 0
	}
	r.Health = score
	switch {
	case score >= 90:
		r.Grade = "A"
	case score >= 75:
		r.Grade = "B"
	case score >= 60:
		r.Grade = "C"
	case score >= 40:
		r.Grade = "D"
	default:
		r.Grade = "F"
	}
	r.DurationMs = time.Since(start).Milliseconds()
	return r, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
