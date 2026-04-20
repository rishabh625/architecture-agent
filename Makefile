# Extract from .env if available
PROJECT_ID ?= $(shell grep GOOGLE_CLOUD_PROJECT .env | cut -d '"' -f 2)
WAF_REPORTS_BUCKET ?= $(shell grep WAF_REPORTS_BUCKET .env | cut -d '"' -f 2)
GOOGLE_API_KEY ?= $(shell grep GOOGLE_API_KEY .env | cut -d '"' -f 2)

# Fallbacks if .env is missing or doesn't have them
PROJECT_ID := $(if $(PROJECT_ID),$(PROJECT_ID),pathfinder-ai-web)
WAF_REPORTS_BUCKET := $(if $(WAF_REPORTS_BUCKET),$(WAF_REPORTS_BUCKET),waf-agent-ai-web-r)

REGION ?= asia-south1
SERVICE_NAME ?= waf-infra-agent
IMAGE_NAME ?= gcr.io/$(PROJECT_ID)/$(SERVICE_NAME)

.PHONY: all build push deploy clean

all: build push deploy

# Build the Docker image
build:
	docker build --platform linux/amd64 -t $(IMAGE_NAME):latest .

# Push the image to Google Container Registry
push:
	docker push $(IMAGE_NAME):latest

# Deploy using Terraform
deploy:
	cd terraform && \
	terraform init && \
	terraform apply -auto-approve \
		-var="project_id=$(PROJECT_ID)" \
		-var="region=$(REGION)" \
		-var="image=$(IMAGE_NAME):latest" \
		-var="google_api_key=$(GOOGLE_API_KEY)" \
		-var="waf_reports_bucket=$(WAF_REPORTS_BUCKET)"

# Clean local build artifacts if any
clean:
	rm -rf artifacts/waf_report.pdf
	rm -rf /tmp/waf_report.pdf

# Help command
help:
	@echo "Available commands:"
	@echo "  make build   - Build the Docker image"
	@echo "  make push    - Push the image to GCR"
	@echo "  make deploy  - Deploy to Cloud Run via Terraform"
	@echo "  make all     - Build, push, and deploy"
