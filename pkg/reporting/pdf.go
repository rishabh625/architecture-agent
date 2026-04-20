package reporting

import (
	"fmt"
	"log"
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
}

// GeneratePDF creates a Well-Architected report as a PDF file.
func GeneratePDF(data ReportData, outputPath string) error {
	log.Printf("GeneratePDF: starting for output %s", outputPath)
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()

	// Header
	pdf.SetFont("Arial", "B", 24)
	pdf.Cell(40, 10, data.Title)
	pdf.Ln(15)

	// Architecture Image (if provided)
	if data.ArchitectureImg != "" {
		log.Printf("GeneratePDF: adding image %s", data.ArchitectureImg)
		pdf.SetFont("Arial", "B", 14)
		pdf.Cell(40, 10, "Architecture Diagram:")
		pdf.Ln(10)

		// We'll try to fit the image
		// Note: gofpdf requires the image format to be supported
		pdf.ImageOptions(data.ArchitectureImg, 10, pdf.GetY(), 180, 0, false, gofpdf.ImageOptions{ImageType: "", ReadDpi: true}, 0, "")
		pdf.Ln(100) // Space after image (approximate)
	}

	// Detailed Summary & Suggestions
	if data.DetailedSummary != "" {
		log.Printf("GeneratePDF: adding summary")
		pdf.Ln(5)
		pdf.SetFont("Arial", "B", 16)
		pdf.Cell(40, 10, "Detailed Summary & Suggestions:")
		pdf.Ln(10)
		pdf.SetFont("Arial", "", 11)
		pdf.MultiCell(180, 6, data.DetailedSummary, "", "", false)
		pdf.Ln(10)
	}

	// Pillars
	log.Printf("GeneratePDF: adding %d pillars", len(data.Pillars))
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
		log.Printf("GeneratePDF: adding %d gaps", len(data.Gaps))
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
		log.Printf("GeneratePDF: MkdirAll failed: %v", err)
		return err
	}

	log.Printf("GeneratePDF: writing output to %s", outputPath)
	err := pdf.OutputFileAndClose(outputPath)
	if err != nil {
		log.Printf("GeneratePDF: OutputFileAndClose failed: %v", err)
	}
	return err
}
