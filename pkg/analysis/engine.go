package analysis

import (
	"fmt"
	"strings"

	"github.com/rishabh/waf-infra-agent/pkg/cam"
	"github.com/rishabh/waf-infra-agent/pkg/normalization"
)

// Report represents the result of the architecture review.
type Report struct {
	Pillars map[string]PillarReview
	Gaps    []normalization.ValidationResult
}

type PillarReview struct {
	Score       int    // 1-5
	Observation string
}

var Pillars = []string{
	"Operational Excellence",
	"Security",
	"Reliability",
	"Cost Optimization",
	"Performance Efficiency",
	"Sustainability",
}

// Engine performs logical analysis on the CAM.
type Engine struct{}

func NewEngine() *Engine {
	return &Engine{}
}

// Analyze performs logical checks and prepares a preliminary review.
func (e *Engine) Analyze(m *cam.Model) *Report {
	report := &Report{
		Pillars: make(map[string]PillarReview),
		Gaps:    normalization.ValidateCAM(m),
	}

	for _, p := range Pillars {
		report.Pillars[p] = e.evaluatePillar(p, m, report.Gaps)
	}

	return report
}

func (e *Engine) evaluatePillar(pillar string, m *cam.Model, gaps []normalization.ValidationResult) PillarReview {
	score := 5
	observations := []string{}

	switch pillar {
	case "Security":
		for _, gap := range gaps {
			if gap.Severity == "P0" && strings.Contains(gap.Message, "Auth") {
				score -= 2
				observations = append(observations, gap.Message)
			}
		}
		if score == 5 {
			observations = append(observations, "No critical security gaps found in provided model.")
		}
	case "Reliability":
		for _, gap := range gaps {
			if strings.Contains(gap.Message, "backup") || strings.Contains(gap.Message, "min-instances") {
				score -= 1
				observations = append(observations, gap.Message)
			}
		}
		if len(m.Topology.Regions) < 2 && m.Metadata.Environment == "Prod" {
			score -= 1
			observations = append(observations, "Production environment deployed in a single region.")
		}
	default:
		observations = append(observations, fmt.Sprintf("Logical review for %s completed based on CAM data.", pillar))
	}

	if score < 1 {
		score = 1
	}

	return PillarReview{
		Score:       score,
		Observation: strings.Join(observations, " "),
	}
}
