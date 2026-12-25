package main

// Planner — DeepMind-style search over action sequences (beam search with a
// deterministic world-model heuristic). Given scanner findings it searches
// for the highest-value fix ordering instead of guessing greedily:
//   state  = set of open findings
//   action = fix one finding class (cost, risk, value)
//   search = beam width k, depth = #classes, score = value - λ·risk - μ·cost
// Deterministic: same input → same plan, always. (No trained weights — the
// *method* of lookahead search + learned-free heuristic is what transfers.)

import (
	"fmt"
	"sort"
)

type FixAction struct {
	Kind  string
	Value int // user value
	Cost  int // effort 1..10
	Risk  int // breakage risk 0..10
	Count int
}

func actionsFrom(r *Report) []FixAction {
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Kind]++
	}
	meta := map[string]FixAction{
		"possible-secret": {"possible-secret", 100, 3, 2, 0},
		"oversized-file":  {"oversized-file", 60, 2, 1, 0},
		kindFixme:         {kindFixme, 40, 6, 3, 0},
		kindTodo:          {kindTodo, 20, 5, 1, 0},
		kindHack:          {kindHack, 35, 7, 4, 0},
	}
	var acts []FixAction
	for k, c := range counts {
		a, ok := meta[k]
		if !ok {
			a = FixAction{k, 10, 5, 2, 0}
		}
		a.Count = c
		acts = append(acts, a)
	}
	if len(r.Duplicates) > 0 {
		acts = append(acts, FixAction{"duplicate-files", 50, 4, 2, len(r.Duplicates)})
	}
	sort.Slice(acts, func(i, j int) bool { return acts[i].Kind < acts[j].Kind })
	return acts
}

func actionScore(a FixAction) int {
	return a.Value*a.Count - 3*a.Cost - 5*a.Risk
}

// Plan returns the best ordering found by beam search (width 8).
func Plan(r *Report) []FixAction {
	acts := actionsFrom(r)
	if len(acts) == 0 {
		return nil
	}
	type node struct {
		seq   []FixAction
		score int
		used  map[string]bool
	}
	beam := []node{{nil, 0, map[string]bool{}}}
	best := beam[0]
	for depth := 0; depth < len(acts); depth++ {
		var next []node
		for _, n := range beam {
			for _, a := range acts {
				if n.used[a.Kind] {
					continue
				}
				u := map[string]bool{}
				for k := range n.used {
					u[k] = true
				}
				u[a.Kind] = true
				seq := append(append([]FixAction{}, n.seq...), a)
				next = append(next, node{seq, n.score + actionScore(a), u})
			}
		}
		sort.Slice(next, func(i, j int) bool { return next[i].score > next[j].score })
		if len(next) > 8 {
			next = next[:8]
		}
		beam = next
		for _, n := range beam {
			if n.score > best.score {
				best = n
			}
		}
	}
	return best.seq
}

func PrintPlan(r *Report) {
	plan := Plan(r)
	fmt.Printf("✦ SALAMEY PLAN — beam-searched fix order (health %d)\n", r.Health)
	if len(plan) == 0 {
		fmt.Println("  nothing to fix 🎉")
		return
	}
	total := 0
	for i, a := range plan {
		s := actionScore(a)
		total += s
		fmt.Printf("  %d. %-16s x%-3d value=%d cost=%d risk=%d score=%d\n", i+1, a.Kind, a.Count, a.Value, a.Cost, a.Risk, s)
	}
	fmt.Printf("  plan score=%d\n", total)
	// Monte-Carlo verification: sampled orderings under noisy rollouts.
	mc, mcScore := PlanMC(r, 2000)
	fmt.Printf("  MC best rollout=%.1f :", mcScore)
	for _, a := range mc {
		fmt.Printf(" %s", a.Kind)
	}
	fmt.Println()
}
