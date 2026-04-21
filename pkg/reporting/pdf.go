package reporting

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/jung-kurt/gofpdf"
)

// ReportData contains all information needed for the PDF report.
type ReportData struct {
	Title           string
	DetailedSummary string
	Pillars         map[string]string
	Gaps            []string
	ArchitectureImg string // Path to the architecture image, if any
	ArchitectureURL string // Signed URL to the uploaded architecture (optional)
}

// GeneratePDF creates a Well-Architected report as a PDF file.
func GeneratePDF(data ReportData, outputPath string) error {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()

	// Header
	pdf.SetFont("Arial", "B", 24)
	pdf.Cell(40, 10, data.Title)
	pdf.Ln(15)

	// Architecture Image (if provided)
	if data.ArchitectureImg != "" {
		pdf.SetFont("Arial", "B", 14)
		pdf.Cell(40, 10, "Architecture Diagram:")
		pdf.Ln(10)

		// We'll try to fit the image
		// Note: gofpdf requires the image format to be supported
		pdf.ImageOptions(data.ArchitectureImg, 10, pdf.GetY(), 180, 0, false, gofpdf.ImageOptions{ImageType: "", ReadDpi: true}, 0, "")
		pdf.Ln(100) // Space after image (approximate)
	}

	// If an Architecture URL is provided, include it in the PDF so readers can
	// download the original uploaded diagram (signed URL expected).
	if data.ArchitectureURL != "" {
		pdf.SetFont("Arial", "B", 14)
		pdf.Cell(40, 10, "Architecture Diagram (download):")
		pdf.Ln(8)
		pdf.SetFont("Arial", "", 10)
		// Print the URL; users can copy it from the PDF viewer.
		pdf.MultiCell(180, 5, data.ArchitectureURL, "", "", false)
		pdf.Ln(6)
	}

	// Detailed Summary & Suggestions
	if data.DetailedSummary != "" {
		pdf.Ln(5)
		pdf.SetFont("Arial", "B", 16)
		pdf.Cell(40, 10, "Detailed Summary & Suggestions:")
		pdf.Ln(10)
		pdf.SetFont("Arial", "", 11)
		pdf.MultiCell(180, 6, data.DetailedSummary, "", "", false)
		pdf.Ln(10)
	}

	// Pillars
	pdf.SetFont("Arial", "B", 16)
	pdf.Cell(40, 10, "Well-Architected Pillar Reviews:")
	pdf.Ln(10)

	pdf.SetFont("Arial", "", 12)
	for name, obs := range data.Pillars {
		pdf.SetFont("Arial", "B", 12)
		pdf.Cell(40, 10, fmt.Sprintf("- %s", name))
		pdf.Ln(6)
		pdf.SetFont("Arial", "", 12)
		pdf.MultiCell(180, 6, obs, "", "", false)
		pdf.Ln(4)
	}

	// Gaps
	if len(data.Gaps) > 0 {
		pdf.Ln(5)
		pdf.SetFont("Arial", "B", 16)
		pdf.Cell(40, 10, "Critical Findings & Gaps:")
		pdf.Ln(10)
		pdf.SetFont("Arial", "", 12)
		for _, gap := range data.Gaps {
			pdf.MultiCell(180, 6, fmt.Sprintf("* %s", gap), "", "", false)
			pdf.Ln(2)
		}
	}

	// Ensure directory exists
	dir := filepath.Dir(outputPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return pdf.OutputFileAndClose(outputPath)
}
