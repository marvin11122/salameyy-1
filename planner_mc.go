package main

// Monte-Carlo plan search: sampled orderings evaluated by simulated
// rollouts over a noisy world model (cost/risk jitter via deterministic
// LCG — reproducible across runs, no time/rand seeds). Pick the ordering
// with the best mean rollout score; tie-break by beam-search score.

type lcg struct{ s uint64 }

func (l *lcg) next(n int) int {
	l.s = l.s*6364136223846793005 + 1442695040888963407
	return int((l.s >> 33) % uint64(n))
}

func rolloutScore(order []FixAction, rng *lcg, trials int) float64 {
	total := 0.0
	for t := 0; t < trials; t++ {
		s := 0
		for _, a := range order {
			jitterC := rng.next(5) - 2 // ±2 cost noise
			jitterR := rng.next(4) - 1 // -1..+2 risk noise
			cost := a.Cost + jitterC
			if cost < 1 {
				cost = 1
			}
			risk := a.Risk + jitterR
			if risk < 0 {
				risk = 0
			}
			s += a.Value*a.Count - 3*cost - 5*risk
		}
		total += float64(s)
	}
	return total / float64(trials)
}

func PlanMC(r *Report, samples int) ([]FixAction, float64) {
	acts := actionsFrom(r)
	if len(acts) == 0 {
		return nil, 0
	}
	rng := &lcg{s: uint64(r.Health*1000 + len(acts)*77 + 42)}
	best := Plan(r)
	bestScore := rolloutScore(best, &lcg{s: 12345}, 64)
	for i := 0; i < samples; i++ {
		// random permutation via LCG shuffle
		perm := append([]FixAction{}, acts...)
		for j := len(perm) - 1; j > 0; j-- {
			k := rng.next(j + 1)
			perm[j], perm[k] = perm[k], perm[j]
		}
		sc := rolloutScore(perm, &lcg{s: 12345}, 64)
		if sc > bestScore {
			bestScore = sc
			best = perm
		}
	}
	return best, bestScore
}
