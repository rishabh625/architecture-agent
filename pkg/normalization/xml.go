package normalization

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/rishabh/waf-infra-agent/pkg/cam"
)

type MxGraphModel struct {
	XMLName xml.Name `xml:"mxGraphModel"`
	Cells   []MxCell `xml:"root>mxCell"`
}

type MxCell struct {
	ID     string `xml:"id,attr"`
	Value  string `xml:"value,attr"`
	Style  string `xml:"style,attr"`
	Parent string `xml:"parent,attr"`
	Source string `xml:"source,attr"`
	Target string `xml:"target,attr"`
}

// ParseXML parses draw.io/Lucidchart XML into a CAM model.
func ParseXML(r io.Reader) (*cam.Model, error) {
	var model MxGraphModel
	if err := xml.NewDecoder(r).Decode(&model); err != nil {
		return nil, fmt.Errorf("failed to decode XML: %w", err)
	}

	cm := &cam.Model{
		Components: []cam.Component{},
		DataFlows:  []cam.DataFlow{},
		Topology:   cam.Topology{},
		Metadata:   cam.Metadata{},
	}

	idMap := make(map[string]*cam.Component)

	for _, cell := range model.Cells {
		// If it has a value and no source/target, it's likely a component
		if cell.Value != "" && cell.Source == "" && cell.Target == "" {
			comp := cam.Component{
				ID:   cell.ID,
				Name: cell.Value,
				Type: inferType(cell.Value, cell.Style),
			}
			cm.Components = append(cm.Components, comp)
			idMap[cell.ID] = &cm.Components[len(cm.Components)-1]
		}
	}

	for _, cell := range model.Cells {
		// If it has source and target, it's a data flow
		if cell.Source != "" && cell.Target != "" {
			flow := cam.DataFlow{
				Source:      cell.Source,
				Destination: cell.Target,
				Protocol:    "Unknown",
				Auth:        "Unknown",
				Sensitivity: "Unknown",
			}
			// Map names if available
			if s, ok := idMap[cell.Source]; ok {
				flow.Source = s.Name
			}
			if d, ok := idMap[cell.Target]; ok {
				flow.Destination = d.Name
			}
			cm.DataFlows = append(cm.DataFlows, flow)
		}
	}

	return cm, nil
}

func inferType(name, style string) string {
	name = strings.ToLower(name)
	style = strings.ToLower(style)

	if strings.Contains(name, "gke") || strings.Contains(style, "kubernetes") {
		return "GKE"
	}
	if strings.Contains(name, "run") || strings.Contains(style, "cloud_run") {
		return "Cloud Run"
	}
	if strings.Contains(name, "sql") || strings.Contains(style, "cloud_sql") {
		return "Cloud SQL"
	}
	if strings.Contains(name, "bucket") || strings.Contains(style, "storage") {
		return "Cloud Storage"
	}
	if strings.Contains(name, "pub") || strings.Contains(style, "pubsub") {
		return "Pub/Sub"
	}
	return "Generic Component"
}
