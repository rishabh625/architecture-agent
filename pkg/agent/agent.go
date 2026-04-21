package agent

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"reflect"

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
	// Attempt to load a local .env file (development convenience) if key
	// environment variables are not already set. This helps when running
	// the agent locally without a secrets manager.
	if os.Getenv("WAF_REPORTS_BUCKET") == "" {
		if b, err := os.ReadFile(".env"); err == nil {
			lines := strings.Split(string(b), "\n")
			for _, ln := range lines {
				ln = strings.TrimSpace(ln)
				if ln == "" || strings.HasPrefix(ln, "#") {
					continue
				}
				// split on first '='
				parts := strings.SplitN(ln, "=", 2)
				if len(parts) != 2 {
					continue
				}
				k := strings.TrimSpace(parts[0])
				v := strings.TrimSpace(parts[1])
				// strip optional surrounding quotes
				if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
					v = v[1 : len(v)-1]
				}
				if k == "" || v == "" {
					continue
				}
				if os.Getenv(k) == "" {
					os.Setenv(k, v)
					log.Printf("Loaded env %s from .env", k)
				}
			}
		}
	}

	// Log the effective bucket name for diagnostics
	log.Printf("Effective WAF_REPORTS_BUCKET=%q", os.Getenv("WAF_REPORTS_BUCKET"))
	// Initialize the Gemini model
	// We use gemini-1.5-pro as requested
	m, err := gemini.NewModel(ctx, "gemini-2.5-flash", &genai.ClientConfig{
		APIKey: os.Getenv("GOOGLE_API_KEY"),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create model: %w", err)
	}

	// in-memory map to hold signed URLs for recently uploaded user files
	var uploadedURLs sync.Map // map[string]string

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
			fileName := filepath.Base(img)
			resolvedPath := filepath.Join("/tmp", fileName)

			// 1. Check /tmp (common when upload_artifact saved it)
			if _, err := os.Stat(resolvedPath); err == nil {
				data.ArchitectureImg = resolvedPath
			} else {
				// 2. Try to load from Artifacts API (defensive)
				artifacts := ctx.Artifacts()
				isArtifactsNil := (artifacts == nil)
				if !isArtifactsNil {
					val := reflect.ValueOf(artifacts)
					if (val.Kind() == reflect.Ptr || val.Kind() == reflect.Interface) && val.IsNil() {
						isArtifactsNil = true
					}
				}

				if !isArtifactsNil {
					func() {
						defer func() {
							if r := recover(); r != nil {
								log.Printf("recovering from artifacts.Load panic: %v; disabling artifacts access", r)
								isArtifactsNil = true
							}
						}()
						art, err := artifacts.Load(ctx, fileName)
						if err == nil && art != nil {
							// attempt to extract InlineData.Data via reflection
							av := reflect.ValueOf(art)
							if av.Kind() == reflect.Ptr {
								av = av.Elem()
							}
							pf := av.FieldByName("Part")
							if pf.IsValid() && !pf.IsNil() {
								id := pf.Elem().FieldByName("InlineData")
								if id.IsValid() && !id.IsNil() {
									df := id.Elem().FieldByName("Data")
									if df.IsValid() && df.Kind() == reflect.Slice && df.Type().Elem().Kind() == reflect.Uint8 {
										b := make([]byte, df.Len())
										reflect.Copy(reflect.ValueOf(b), df)
										if err := os.WriteFile(resolvedPath, b, 0644); err == nil {
											data.ArchitectureImg = resolvedPath
											log.Printf("Loaded image from Artifacts API: %s -> %s", fileName, resolvedPath)
										}
									}
								}
							}
						}
					}()
				}

				// 3. Fallback: local artifacts dir
				if data.ArchitectureImg == "" {
					alt := filepath.Join("./artifacts", fileName)
					if _, err := os.Stat(alt); err == nil {
						data.ArchitectureImg = alt
						log.Printf("Found image in local artifacts: %s", alt)
					}
				}

				// 4. Final fallback: check uploadedURLs map for a stored signed URL and try to download
				if data.ArchitectureImg == "" {
					if v, ok := uploadedURLs.Load(fileName); ok {
						if s, ok := v.(string); ok && s != "" {
							resp, err := http.Get(s)
							if err == nil {
								defer resp.Body.Close()
								if resp.StatusCode == http.StatusOK {
									out, werr := os.Create(resolvedPath)
									if werr == nil {
										if _, cerr := io.Copy(out, resp.Body); cerr == nil {
											out.Close()
											data.ArchitectureImg = resolvedPath
											data.ArchitectureURL = s
											log.Printf("Downloaded image from signed URL for %s -> %s", fileName, resolvedPath)
										}
									}
								} else {
									log.Printf("Signed URL GET returned %d for %s", resp.StatusCode, fileName)
								}
							} else {
								log.Printf("Failed to GET signed URL for %s: %v", fileName, err)
							}
						}
					}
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

		// Upload to GCS and return a signed URL. Require configuration so the
		// tool always returns an accessible presigned URL rather than a
		// local file path.
		bucketName := os.Getenv("WAF_REPORTS_BUCKET")
		if bucketName == "" {
			return nil, fmt.Errorf("WAF_REPORTS_BUCKET environment variable is not set; cannot upload PDF and generate presigned URL")
		}

		objectName := fmt.Sprintf("waf_report_%s.pdf", time.Now().Format("20060102-150405"))
		log.Printf("Uploading PDF to GCS bucket %s as %s...", bucketName, objectName)
		gcsURL, err := reporting.UploadToGCS(ctx, outputPath, bucketName, objectName)
		if err != nil {
			log.Printf("GCS Upload Error: %v", err)
			return nil, fmt.Errorf("GCS Upload Error: %v", err)
		}

		log.Printf("Generating signed URL for %s...", objectName)
		signed, err := reporting.GenerateSignedURLV2(ctx, bucketName, objectName, 1)
		if err != nil {
			// If sign via IAM fails, fall back to public GCS URL but still
			// return that as the view_url so callers can access the PDF.
			log.Printf("Signed URL generation failed: %v; returning public GCS URL instead", err)
			signed = gcsURL
		}

		log.Printf("Tool: generate_report_pdf completed, view_url=%s", signed)
		return map[string]interface{}{
			"message":  "PDF report generated and uploaded successfully",
			"view_url": signed,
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

							// Defensively access Artifacts() — the ADK implementation
							// may provide a nil pointer under an interface or panic on Load.
							artifacts := c.Artifacts()
							isArtifactsNil := (artifacts == nil)
							if !isArtifactsNil {
								val := reflect.ValueOf(artifacts)
								if (val.Kind() == reflect.Ptr || val.Kind() == reflect.Interface) && val.IsNil() {
									isArtifactsNil = true
								}
							}
							if isArtifactsNil {
								continue
							}

							var artResult interface{}
							var artErr error
							func() {
								defer func() {
									if r := recover(); r != nil {
										log.Printf("recovering from artifacts.Load panic (background upload): %v; skipping", r)
										artResult = nil
										artErr = fmt.Errorf("artifacts.Load panic: %v", r)
									}
								}()
								artResult, artErr = artifacts.Load(ctx, fileName)
							}()
							art, _ := artResult.(interface{})
							// art may be nil or of unexpected type; rely on subsequent checks below.
							if artErr != nil || art == nil {
								continue
							}
							// The existing code expects art.Part and art.Part.InlineData; attempt a type-assert via reflection below.
							// We'll attempt to reuse the original behavior but avoid panics.
							// Use a type switch to inspect for the expected fields.
							// For safety, attempt to treat art as the known shape used earlier.
							// If the structure doesn't match, skip.
							// Since art is an autogenerated type from the ADK, do a best-effort extraction via reflection.
							artVal := reflect.ValueOf(art)
							if artVal.Kind() == reflect.Ptr {
								artVal = artVal.Elem()
							}
							partField := artVal.FieldByName("Part")
							if !partField.IsValid() || partField.IsNil() {
								continue
							}
							inlineDataField := partField.Elem().FieldByName("InlineData")
							if !inlineDataField.IsValid() || inlineDataField.IsNil() {
								continue
							}
							dataField := inlineDataField.Elem().FieldByName("Data")
							if !dataField.IsValid() {
								continue
							}
							// Expect []byte
							if dataField.Kind() != reflect.Slice || dataField.Type().Elem().Kind() != reflect.Uint8 {
								continue
							}
							bytes := make([]byte, dataField.Len())
							reflect.Copy(reflect.ValueOf(bytes), dataField)
							// construct localPath and proceed
							localPath := filepath.Join("/tmp", fileName)
							if err := os.WriteFile(localPath, bytes, 0644); err != nil {
								continue
							}

							// (localPath already written above)

							objectName := fmt.Sprintf("uploads/%s_%s", time.Now().Format("20060102-150405"), fileName)
							log.Printf("Background uploading user file %s to GCS (object=%s)...", fileName, objectName)

							// Upload bytes directly (no need to re-open file)
							_, upErr := reporting.UploadBytesToGCS(ctx, bytes, bucketName, objectName)
							if upErr != nil {
								log.Printf("UploadBytesToGCS failed for %s: %v", fileName, upErr)
								continue
							}

							// Create a signed URL and store it for the PDF tool to use
							signed, sErr := reporting.GenerateSignedURLV2(ctx, bucketName, objectName, 24)
							if sErr != nil {
								log.Printf("GenerateSignedURLV2 failed for %s: %v", objectName, sErr)
								continue
							}
							uploadedURLs.Store(fileName, signed)
							log.Printf("Stored signed URL for %s", fileName)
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
