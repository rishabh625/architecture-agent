package normalization

import (
	"strings"
	"testing"
)

func TestParseXML(t *testing.T) {
	xmlInput := `
	<mxGraphModel>
		<root>
			<mxCell id="0" />
			<mxCell id="1" parent="0" />
			<mxCell id="comp1" value="GKE Cluster" style="kubernetes" parent="1" />
			<mxCell id="comp2" value="Cloud SQL" style="cloud_sql" parent="1" />
			<mxCell id="flow1" source="comp1" target="comp2" parent="1" />
		</root>
	</mxGraphModel>`

	model, err := ParseXML(strings.NewReader(xmlInput))
	if err != nil {
		t.Fatalf("ParseXML failed: %v", err)
	}

	if len(model.Components) != 2 {
		t.Errorf("expected 2 components, got %d", len(model.Components))
	}

	if len(model.DataFlows) != 1 {
		t.Errorf("expected 1 data flow, got %d", len(model.DataFlows))
	}

	foundSQL := false
	for _, comp := range model.Components {
		if comp.Name == "Cloud SQL" && comp.Type == "Cloud SQL" {
			foundSQL = true
		}
	}
	if !foundSQL {
		t.Errorf("Cloud SQL component not correctly identified")
	}

	if model.DataFlows[0].Source != "GKE Cluster" {
		t.Errorf("expected flow source 'GKE Cluster', got '%s'", model.DataFlows[0].Source)
	}
}
