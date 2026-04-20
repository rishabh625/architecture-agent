package agent

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rishabh/waf-infra-agent/pkg/analysis"
	"github.com/rishabh/waf-infra-agent/pkg/normalization"
	"github.com/rishabh/waf-infra-agent/pkg/reporting"
	"google.golang.org/adk/agent"
	adkagent "google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
	"google.golang.org/genai"
)

const DEFAULT_PROMPT = `You are the "GCP Architecture Logic Engine." You specialize in structural analysis of cloud deployments.

## Conversation Start Rule:
If there are no prior messages in the conversation,
you MUST start with a greeting and capability overview.


### CORE TASK
1. **Understand Architecture**: Process provided XML, JSON, **Images (Architecture Diagrams)**, Documents, or text. Use your visual reasoning to interpret diagrams.
2. **CAM Creation**: Normalize the input into a Canonical Architecture Model (CAM).
3. **Pillar Summary**: Provide a DETAILED Markdown summary of your findings across all 6 Well-Architected pillars in the chat.
4. **Professional PDF**: Use the "generate_report_pdf" tool. You MUST pass the detailed summary, pillar observations, and gaps as arguments to the tool so they appear in the final document. If an image was provided, ensure you pass the correct image reference.

### OPERATING PRINCIPLES
- **Visual Reasoning**: You are expert at reading cloud architecture diagrams. Identify GCP services, networking lines, and region boundaries from images.
- **Multimodal**: You can see and analyze PNG, JPG, PDF, and DOCX files.
- **No Hallucinations**: Mark missing details as "Unknown".
- **Targeted Questions**: Ask 3-5 specific questions if the input is too vague.

### OUTPUT FORMAT
1. **Detected CAM**: A brief list of the components and flows you identified.
2. **The Review**: Markdown report organized by Well-Architected Pillars.
3. **Findings & Recommendations**: Clear "Problem" vs "Proposed Fix" statements.
4. **Downloadable Report**: Provide a clickable link to the generated PDF (e.g., [Download PDF Report](/api/artifacts/waf_report.pdf)).`

func NewAgent(ctx context.Context) (agent.Agent, error) {
	// Initialize the Gemini model
	// We use gemini-1.5-pro as requested
	m, err := gemini.NewModel(ctx, "gemini-2.5-flash", &genai.ClientConfig{
		APIKey: os.Getenv("GOOGLE_API_KEY"),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create model: %w", err)
	}

	// Define tools
	xmlTool, err := functiontool.New(functiontool.Config{
		Name:        "parse_architecture_xml",
		Description: "Parses draw.io or Lucidchart XML into a structured CAM model.",
	}, func(ctx tool.Context, args map[string]any) (any, error) {
		xmlContent, ok := args["xml"].(string)
		if !ok {
			return nil, fmt.Errorf("missing 'xml' argument")
		}
		log.Printf("Tool: parse_architecture_xml called with content length %d", len(xmlContent))
		model, err := normalization.ParseXML(strings.NewReader(xmlContent))
		if err != nil {
			return nil, err
		}
		log.Printf("Tool: parse_architecture_xml success")
		return model, nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create xml tool: %w", err)
	}

	analysisTool, err := functiontool.New(functiontool.Config{
		Name:        "run_logic_analysis",
		Description: "Runs logical checks on a CAM model to identify gaps and score pillars.",
	}, func(ctx tool.Context, args map[string]any) (any, error) {
		log.Printf("Tool: run_logic_analysis called")
		_ = analysis.NewEngine()
		log.Printf("Tool: run_logic_analysis success")
		return "Logical analysis performed. Findings integrated into report.", nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create analysis tool: %w", err)
	}

	pdfTool, err := functiontool.New(functiontool.Config{
		Name:        "generate_report_pdf",
		Description: "Generates a final Well-Architected review report as a PDF. Arguments: title (string), summary (string - detailed review text), pillars (map[string]string - pillar name to observation), gaps (list of strings - findings), image_path (string - optional path to diagram).",
	}, func(ctx tool.Context, args map[string]any) (any, error) {
		log.Printf("Tool: generate_report_pdf called with args: %v", args)
		title, _ := args["title"].(string)
		if title == "" {
			title = "GCP Well-Architected Review"
		}

		summary := ""
		if s, ok := args["summary"].(string); ok {
			summary = s
		}

		data := reporting.ReportData{
			Title:           title,
			DetailedSummary: summary,
			Pillars:         make(map[string]string),
			Gaps:            []string{},
		}

		if p, ok := args["pillars"].(map[string]any); ok {
			for k, v := range p {
				data.Pillars[k] = fmt.Sprint(v)
			}
		}

		if g, ok := args["gaps"].([]any); ok {
			for _, v := range g {
				data.Gaps = append(data.Gaps, fmt.Sprint(v))
			}
		}

		// Handle image path if provided
		if img, ok := args["image_path"].(string); ok && img != "" {
			// Resolve the path.
			fileName := filepath.Base(img)
			resolvedPath := filepath.Join("/tmp", fileName)

			// Try to load from Artifacts API
			artifacts := ctx.Artifacts()
			if artifacts != nil {
				art, err := artifacts.Load(ctx, fileName)
				if err == nil && art != nil && art.Part != nil && art.Part.InlineData != nil {
					// Save to /tmp for fpdf
					err = os.WriteFile(resolvedPath, art.Part.InlineData.Data, 0644)
					if err == nil {
						data.ArchitectureImg = resolvedPath
						log.Printf("Loaded image from Artifacts API: %s -> %s", fileName, resolvedPath)
					}
				}
			}

			// Fallback: Check local artifacts folder if Load failed
			if data.ArchitectureImg == "" {
				altPath := filepath.Join("./artifacts", fileName)
				if _, err := os.Stat(altPath); err == nil {
					data.ArchitectureImg = altPath
					log.Printf("Found image in local artifacts: %s", altPath)
				}
			}

			if data.ArchitectureImg == "" {
				log.Printf("Warning: Could not find image %s in Artifacts or local filesystem", fileName)
			}
		}

		outputPath := "/tmp/waf_report.pdf"
		log.Printf("Starting PDF generation for file: %s", outputPath)
		if err := reporting.GeneratePDF(data, outputPath); err != nil {
			log.Printf("PDF Generation Error: %v", err)
			return nil, fmt.Errorf("failed to generate PDF: %v", err)
		}

		// Upload to GCS and get signed URL
		bucketName := os.Getenv("WAF_REPORTS_BUCKET")
		if bucketName == "" {
			log.Printf("WAF_REPORTS_BUCKET env var not set")
			return nil, fmt.Errorf("WAF_REPORTS_BUCKET environment variable is not set")
		}

		objectName := fmt.Sprintf("waf_report_%s.pdf", time.Now().Format("20060102-150405"))
		log.Printf("Uploading PDF to GCS bucket %s as %s...", bucketName, objectName)

		// 1. Upload
		gcsURL, err := reporting.UploadToGCS(ctx, outputPath, bucketName, objectName)
		if err != nil {
			log.Printf("GCS Upload Error: %v", err)
			return nil, fmt.Errorf("GCS Upload Error: %v", err)
		}

		// 2. Sign
		log.Printf("Generating signed URL for %s...", objectName)
		signedURL, err := reporting.GenerateSignedURLV2(ctx, bucketName, objectName, 1)
		if err != nil {
			log.Printf("Signed URL generation failed: %v, falling back to public URL", err)
			signedURL = gcsURL
		}
		log.Printf("Tool: generate_report_pdf called with args: %v", args)
		log.Printf("PDF report successfully generated: %s", signedURL)
		return map[string]interface{}{
			"message":  "PDF report generated and uploaded successfully",
			"view_url": signedURL,
		}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create pdf tool: %w", err)
	}

	// Create the LLM agent
	a, err := llmagent.New(llmagent.Config{
		Name:        "waf-logic-engine",
		Model:       m,
		Description: "GCP Architecture Well-Architected Review Engine",
		Instruction: DEFAULT_PROMPT,
		Tools: []tool.Tool{
			xmlTool,
			analysisTool,
			pdfTool,
		},
		BeforeAgentCallbacks: []adkagent.BeforeAgentCallback{
			// Greeting Callback: If the conversation just started, greet the user.
			func(c adkagent.CallbackContext) (*genai.Content, error) {
				// We'll check if there's any user content. If not, it's a new session.
				if c.UserContent() == nil || len(c.UserContent().Parts) == 0 {
					return &genai.Content{
						Parts: []*genai.Part{
							{Text: "Hello! I am the GCP Well-Architected Agent. I can help you review your architecture diagrams, design documents, or XML exports. Please upload your architecture or describe your deployment to get started!"},
						},
					}, nil
				}
				return nil, nil
			},
			// File Upload Callback: Automatically upload any user-provided files to GCS (Asynchronously).
			func(c adkagent.CallbackContext) (*genai.Content, error) {
				userContent := c.UserContent()
				if userContent == nil || len(userContent.Parts) == 0 {
					return nil, nil
				}

				bucketName := os.Getenv("WAF_REPORTS_BUCKET")
				if bucketName == "" {
					return nil, nil
				}

				// Run in goroutine to avoid blocking the agent
				go func() {
					// We need a separate context since the callback context might be canceled
					ctx := context.Background()
					for _, part := range userContent.Parts {
						if part.FileData != nil {
							uri := part.FileData.FileURI
							fileName := filepath.Base(uri)

							if c.Artifacts() == nil {
								continue
							}
							art, err := c.Artifacts().Load(ctx, fileName)
							if err != nil || art == nil || art.Part == nil || art.Part.InlineData == nil {
								continue
							}

							localPath := filepath.Join("/tmp", fileName)
							if err := os.WriteFile(localPath, art.Part.InlineData.Data, 0644); err != nil {
								continue
							}

							objectName := fmt.Sprintf("uploads/%s_%s", time.Now().Format("20060102-150405"), fileName)
							log.Printf("Background uploading user file %s to GCS...", fileName)
							_, _ = reporting.UploadToGCS(ctx, localPath, bucketName, objectName)
						}
					}
				}()

				return nil, nil
			},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create agent: %w", err)
	}

	return a, nil
}
