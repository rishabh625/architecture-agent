package normalization

import (
	"fmt"
	"strings"

	"github.com/rishabh/waf-infra-agent/pkg/cam"
)

// ValidationResult represents a gap or risk found during CAM validation.
type ValidationResult struct {
	Severity string // P0, P1, P2, P3
	Message  string
}

// ValidateCAM checks the model for "Critical Ignorance".
func ValidateCAM(m *cam.Model) []ValidationResult {
	var results []ValidationResult

	for _, comp := range m.Components {
		// Rule: Databases must have a backup policy mentioned or defined in properties.
		if strings.Contains(strings.ToLower(comp.Type), "sql") || strings.Contains(strings.ToLower(comp.Type), "database") {
			if _, ok := comp.Properties["backup_policy"]; !ok {
				results = append(results, ValidationResult{
					Severity: "P1",
					Message:  fmt.Sprintf("Component %s (%s) has no backup policy defined.", comp.Name, comp.Type),
				})
			}
		}

		// Rule: Cloud Run in Prod should have min-instances > 0 for reliability.
		if comp.Type == "Cloud Run" && m.Metadata.Environment == "Prod" {
			min, ok := comp.ScalingConfig["min-instances"]
			if !ok || min == "0" {
				results = append(results, ValidationResult{
					Severity: "P2",
					Message:  fmt.Sprintf("Cloud Run service %s in Prod has min-instances set to 0 (potential cold starts).", comp.Name),
				})
			}
		}
	}

	// Rule: High sensitivity data flows should use IAM/IAP.
	for _, flow := range m.DataFlows {
		if strings.ToLower(flow.Sensitivity) == "high" && (flow.Auth == "" || strings.ToLower(flow.Auth) == "none" || flow.Auth == "Unknown") {
			results = append(results, ValidationResult{
				Severity: "P0",
				Message:  fmt.Sprintf("High sensitivity data flow from %s to %s lacks explicit Auth (IAM/IAP).", flow.Source, flow.Destination),
			})
		}
	}

	return results
}
