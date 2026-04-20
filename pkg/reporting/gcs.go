package reporting

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iamcredentials/v1"
)

// UploadToGCS uploads a file to a GCS bucket and returns the public URL.
// It creates the bucket if it does not exist.
func UploadToGCS(ctx context.Context, localPath, bucketName, objectName string) (string, error) {
	client, err := storage.NewClient(ctx)
	if err != nil {
		return "", fmt.Errorf("storage.NewClient: %w", err)
	}
	defer client.Close()

	// Check if bucket exists
	bucket := client.Bucket(bucketName)
	_, err = bucket.Attrs(ctx)
	if err != nil {
		// Attempt to create if any error occurs (might be 404)
		projectID := os.Getenv("GOOGLE_CLOUD_PROJECT")
		if projectID == "" {
			return "", fmt.Errorf("GOOGLE_CLOUD_PROJECT environment variable is required to create bucket")
		}
		// Create bucket (will fail if it exists but we couldn't check, or if permissions lack)
		if err := bucket.Create(ctx, projectID, &storage.BucketAttrs{
			Location: "asia-south1",
		}); err != nil {
			// If creation fails because it already exists, that's fine
			// Otherwise, return the original check error
			return "", fmt.Errorf("GCS: failed to check/create bucket %s: %w", bucketName, err)
		}
	}

	f, err := os.Open(localPath)
	if err != nil {
		log.Printf("GCS: failed to open local file %s: %v", localPath, err)
		return "", err
	}
	defer f.Close()

	wc := bucket.Object(objectName).NewWriter(ctx)
	if _, err = io.Copy(wc, f); err != nil {
		log.Printf("GCS: failed to copy data to bucket: %v", err)
		return "", err
	}
	if err := wc.Close(); err != nil {
		log.Printf("GCS: failed to close writer: %v", err)
		return "", err
	}

	log.Printf("GCS: upload successful")
	return fmt.Sprintf("https://storage.googleapis.com/%s/%s", bucketName, objectName), nil
}

const targetSA = "crawler-runner@pathfinder-ai-web.iam.gserviceaccount.com"

// GenerateSignedURLV2 creates a V4 signed URL using the specified Service Account.
func GenerateSignedURLV2(ctx context.Context, bucketName, objectName string, expirationHours int) (string, error) {
	log.Printf("GCS: generating signed URL for %s/%s using SA %s", bucketName, objectName, targetSA)
	// Initialize IAM Credentials client to handle remote signing
	iamService, err := iamcredentials.NewService(ctx)
	if err != nil {
		log.Printf("GCS: iamcredentials.NewService failed: %v", err)
		return "", fmt.Errorf("iamcredentials.NewService: %w", err)
	}

	opts := &storage.SignedURLOptions{
		Scheme:         storage.SigningSchemeV4,
		Method:         "GET",
		GoogleAccessID: targetSA,
		Expires:        time.Now().Add(time.Duration(expirationHours) * time.Hour),

		// The SignBytes callback sends the string to Google's IAM API to be signed
		// because the local environment doesn't have the private key.
		SignBytes: func(payload []byte) ([]byte, error) {
			log.Printf("GCS: SignBytes callback triggered for payload of size %d", len(payload))
			name := fmt.Sprintf("projects/-/serviceAccounts/%s", targetSA)

			rb := &iamcredentials.SignBlobRequest{
				Payload: base64.StdEncoding.EncodeToString(payload),
			}

			resp, err := iamService.Projects.ServiceAccounts.SignBlob(name, rb).Context(ctx).Do()
			if err != nil {
				log.Printf("GCS: IAM SignBlob API failed: %v", err)
				return nil, fmt.Errorf("iam.SignBlob: %w", err)
			}

			// ✅ FIX: decode base64 → raw bytes
			decoded, err := base64.StdEncoding.DecodeString(resp.SignedBlob)
			if err != nil {
				log.Printf("GCS: failed to decode signed blob: %v", err)
				return nil, fmt.Errorf("decode error: %w", err)
			}

			log.Printf("GCS: SignBytes successful")
			return decoded, nil
		},
	}

	u, err := storage.SignedURL(bucketName, objectName, opts)
	if err != nil {
		log.Printf("GCS: storage.SignedURL failed: %v", err)
		return "", fmt.Errorf("storage.SignedURL: %w", err)
	}

	log.Printf("GCS: signed URL generated: %s", u)
	return u, nil
}

// GenerateSignedURL creates a signed URL for a GCS object valid for a specified duration.
func GenerateSignedURL(bucketName, objectName string, expiration int) (string, error) {
	// Note: In production, you should use a service account with 'iam.serviceAccounts.signBlob' permission.
	// For ADK/Cloud Run, the default credentials might not support signing without additional config.
	// We'll try to use the standard SignedURL method.

	// This usually requires GOOGLE_APPLICATION_CREDENTIALS to be set to a service account key file
	// or the service account to be impersonated.

	// If signing is not possible, we fall back to the public URL.

	opts := &storage.SignedURLOptions{
		Scheme:  storage.SigningSchemeV4,
		Method:  "GET",
		Expires: time.Now().Add(time.Duration(expiration) * time.Hour),
	}

	// We need a client to sign
	ctx := context.Background()
	client, err := storage.NewClient(ctx)
	if err != nil {
		return "", err
	}
	defer client.Close()

	u, err := client.Bucket(bucketName).SignedURL(objectName, opts)
	if err != nil {
		// Fallback: If signing fails (often due to missing credentials),
		// we'll attempt to make the object public so it's still accessible.
		acl := client.Bucket(bucketName).Object(objectName).ACL()
		if aclErr := acl.Set(ctx, storage.AllUsers, storage.RoleReader); aclErr != nil {
			return fmt.Sprintf("https://storage.googleapis.com/%s/%s", bucketName, objectName), fmt.Errorf("signing failed: %v, and public ACL failed: %v", err, aclErr)
		}
		return fmt.Sprintf("https://storage.googleapis.com/%s/%s", bucketName, objectName), nil
	}

	return u, nil
}
