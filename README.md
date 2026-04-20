# WAF Infra Agent (GCP Well-Architected Logic Engine)

This service is a Cloud Run based AI agent built with the Google ADK (Agent Development Kit). It performs "Well-Architected" reviews of GCP architectures by parsing XML (draw.io/Lucidchart) or text documents into a Canonical Architecture Model (CAM) and applying logical reasoning via Gemini 1.5 Pro.

## Features

- **Multimodal Ingestion**: Accepts architecture diagrams (PNG, JPG), design docs (PDF, DOCX), and XML (draw.io/Lucidchart).
- **XML Ingestor**: Automatically extracts components and data flows from XML cells.
- **Logical Validation**: Checks for "Critical Ignorance" gaps like missing backups or insecure flows.
- **PDF Report Generation**: Generates a professional PDF report including the architecture diagram and pillar scores.
- **Pillar Scoring**: Organizes findings into the 6 Well-Architected Pillars.
- **Pure Reasoning**: Uses Gemini 1.5 Pro's native architectural knowledge.

## Deployment to Cloud Run

1. **Build and Push the Image:**
   ```bash
   gcloud builds submit --tag gcr.io/[PROJECT_ID]/waf-infra-agent
   ```

2. **Deploy to Cloud Run:**
   ```bash
   gcloud run deploy waf-infra-agent \
     --image gcr.io/[PROJECT_ID]/waf-infra-agent \
     --platform managed \
     --region [REGION] \
     --allow-unauthenticated # (Optional, recommended to use IAM auth for internal use)
   ```

3. **Set Environment Variables:**
   The agent requires a `GOOGLE_API_KEY` or appropriate IAM permissions to access Vertex AI/Gemini.

## Usage

Once deployed, you can interact with the agent via its API or the ADK web interface (if enabled).

### Example Input
Provide an XML export from draw.io or a text description like:
> "We have a Cloud Run service in US-Central1 connected to a Cloud SQL instance. It's a production environment with an SLO of 99.9%."

The agent will:
1. Normalize this into a CAM.
2. Validate against best practices.
3. Generate a Markdown report.


gcloud iam service-accounts add-iam-policy-binding \
  crawler-runner@pathfinder-ai-web.iam.gserviceaccount.com \
  --member="serviceAccount:crawler-runner@pathfinder-ai-web.iam.gserviceaccount.com" \
  --role="roles/iam.serviceAccountTokenCreator" \
  --project=pathfinder-ai-web


  gcloud iam service-accounts add-iam-policy-binding \
  crawler-runner@pathfinder-ai-web.iam.gserviceaccount.com \
  --member="user:rishabmishra131@gmail.com" \
  --role="roles/iam.serviceAccountTokenCreator"