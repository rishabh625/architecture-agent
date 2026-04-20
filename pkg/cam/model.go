package cam

import "encoding/json"

// Model represents the Canonical Architecture Model (CAM)
type Model struct {
	Components []Component `json:"components"`
	Topology   Topology    `json:"topology"`
	DataFlows  []DataFlow  `json:"data_flows"`
	Metadata   Metadata    `json:"metadata"`
}

type Component struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Type          string            `json:"type"` // e.g., GKE, Cloud Run, Cloud SQL
	ScalingConfig map[string]string `json:"scaling_config"`
	Runtime       string            `json:"runtime"`
	Properties    map[string]any    `json:"properties"`
}

type Topology struct {
	Regions           []string           `json:"regions"`
	Zones             []string           `json:"zones"`
	NetworkBoundaries []NetworkBoundary `json:"network_boundaries"`
}

type NetworkBoundary struct {
	Name    string   `json:"name"` // e.g., VPC, Subnet
	Type    string   `json:"type"`
	Range   string   `json:"range,omitempty"`
	Members []string `json:"members"` // IDs of components in this boundary
}

type DataFlow struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Protocol    string `json:"protocol"` // e.g., HTTPS, gRPC
	Auth        string `json:"auth"`     // e.g., IAM, IAP, None
	Sensitivity string `json:"sensitivity"` // e.g., High, Medium, Low
}

type Metadata struct {
	SLOTargets         map[string]string `json:"slo_targets"`
	Environment        string            `json:"environment"`         // e.g., Prod, Dev
	BusinessCriticality string            `json:"business_criticality"` // e.g., High, Medium, Low
}

func (m *Model) ToJSON() (string, error) {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
