package domain

// SkillEvidence records what the target actually observed. A nil trigger is
// different from observing a completed run in which the skill was not used.
type SkillEvidence struct {
	SkillID         string `json:"skill_id,omitempty"`
	ShouldTrigger   *bool  `json:"should_trigger"`
	Triggered       *bool  `json:"triggered"`
	TokensMeasured  bool   `json:"tokens_measured"`
	LatencyMeasured bool   `json:"latency_measured"`
	CostMeasured    bool   `json:"cost_measured"`
}

type SkillReport struct {
	PlannedPairs       int      `json:"planned_pairs"`
	ValidPairs         int      `json:"valid_pairs"`
	PairCoverage       *float64 `json:"pair_coverage"`
	TriggerKnown       int      `json:"trigger_known"`
	TriggerUnknown     int      `json:"trigger_unknown"`
	TP                 int      `json:"tp"`
	FP                 int      `json:"fp"`
	FN                 int      `json:"fn"`
	TN                 int      `json:"tn"`
	Accuracy           *float64 `json:"accuracy"`
	Precision          *float64 `json:"precision"`
	Recall             *float64 `json:"recall"`
	F1                 *float64 `json:"f1"`
	FalsePositiveRate  *float64 `json:"false_positive_rate"`
	BaselinePassRate   *float64 `json:"baseline_pass_rate"`
	CandidatePassRate  *float64 `json:"candidate_pass_rate"`
	PassRateDelta      *float64 `json:"pass_rate_delta"`
	Improvements       int      `json:"improvements"`
	Regressions        int      `json:"regressions"`
	TokenPairs         int      `json:"token_pairs"`
	LatencyPairs       int      `json:"latency_pairs"`
	MeanTokenDelta     *float64 `json:"mean_token_delta"`
	MeanLatencyDeltaMS *float64 `json:"mean_latency_delta_ms"`
}
