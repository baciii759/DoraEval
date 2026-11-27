package evaluator

import (
	"math"
	"sort"
)

// PassAtK computes the unbiased estimator for pass@k:
// 1 - C(n - c, k) / C(n, k)
func PassAtK(n, c, k int) float64 {
	if n <= 0 || k <= 0 || c <= 0 {
		return 0
	}
	if k > n {
		k = n
	}
	if n-c < k {
		return 1.0
	}
	prod := 1.0
	for i := 0; i < k; i++ {
		prod *= float64(n-c-i) / float64(n-i)
	}
	return Round4(1.0 - prod)
}

// PassPowerK computes pass^k = (c / n)^k, measuring autonomous consistency across k consecutive runs.
func PassPowerK(n, c, k int) float64 {
	if n <= 0 || k <= 0 || c <= 0 {
		return 0
	}
	rate := float64(c) / float64(n)
	return Round4(math.Pow(rate, float64(k)))
}

// CohensKappa computes inter-annotator agreement (Human vs LLM Judge) from a 2x2 confusion matrix.
func CohensKappa(tp, tn, fp, fn int) float64 {
	total := float64(tp + tn + fp + fn)
	if total == 0 {
		return 0
	}
	po := float64(tp+tn) / total
	pHumanPos := float64(tp+fn) / total
	pJudgePos := float64(tp+fp) / total
	pHumanNeg := float64(tn+fp) / total
	pJudgeNeg := float64(tn+fn) / total
	pe := pHumanPos*pJudgePos + pHumanNeg*pJudgeNeg
	if math.Abs(1.0-pe) < 1e-9 {
		if po == 1.0 {
			return 1.0
		}
		return 0
	}
	return Round4((po - pe) / (1.0 - pe))
}

// Percentile computes the p-th percentile (0..100) over a slice of float64 values.
func Percentile(vals []float64, p float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	if p <= 0 {
		return cp[0]
	}
	if p >= 100 {
		return cp[len(cp)-1]
	}
	idx := (p / 100.0) * float64(len(cp)-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return Round4(cp[lo])
	}
	frac := idx - float64(lo)
	return Round4(cp[lo]*(1-frac) + cp[hi]*frac)
}

func Round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
