provider "google" {
  project = var.project_id
  region  = var.region
}

variable "project_id" {
  description = "The GCP project ID"
  type        = string
  default     = "pathfinder-ai-web"
}

variable "region" {
  description = "The region to deploy to"
  type        = string
  default     = "asia-south1"
}

variable "service_name" {
  description = "The name of the Cloud Run service"
  type        = string
  default     = "waf-infra-agent"
}

variable "image" {
  description = "The Docker image to deploy"
  type        = string
}

variable "service_account_email" {
  description = "The service account to run as"
  type        = string
  default     = "crawler-runner@pathfinder-ai-web.iam.gserviceaccount.com"
}

variable "google_api_key" {
  description = "API Key for Gemini"
  type        = string
  sensitive   = true
}

variable "waf_reports_bucket" {
  description = "Bucket name for PDF reports"
  type        = string
  default     = "waf-agent-ai-web-r"
}

resource "google_cloud_run_v2_service" "default" {
  name     = var.service_name
  location = var.region
  ingress  = "INGRESS_TRAFFIC_ALL"
  deletion_protection = false  # 👈 change this

  template {
    service_account = var.service_account_email
    
    containers {
      image = var.image
      
      env {
        name  = "GOOGLE_API_KEY"
        value = var.google_api_key
      }
      env {
        name  = "WAF_REPORTS_BUCKET"
        value = var.waf_reports_bucket
      }
      env {
        name  = "GOOGLE_CLOUD_PROJECT"
        value = var.project_id
      }
      
      ports {
        container_port = 8080
      }
      
      resources {
        limits = {
          cpu    = "1"
          memory = "1024Mi"
        }
      }
    }
  }
}

# Allow unauthenticated access (Change this if you want it private)
resource "google_cloud_run_v2_service_iam_member" "noauth" {
  location = google_cloud_run_v2_service.default.location
  name     = google_cloud_run_v2_service.default.name
  role     = "roles/run.invoker"
  member   = "allUsers"
}

output "service_url" {
  value = google_cloud_run_v2_service.default.uri
}
