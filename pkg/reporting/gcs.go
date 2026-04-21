package reporting

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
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
		if createErr := bucket.Create(ctx, projectID, nil); createErr != nil {
			// If creation fails because it already exists, that's fine
			// Otherwise, return the original check error
			return "", fmt.Errorf("GCS: failed to check/create bucket %s: %w", bucketName, err)
		}
	}

	f, err := os.Open(localPath)
	if err != nil {
		return "", fmt.Errorf("os.Open: %w", err)
	}
	defer f.Close()

	wc := bucket.Object(objectName).NewWriter(ctx)
	if _, err = io.Copy(wc, f); err != nil {
		return "", fmt.Errorf("io.Copy: %w", err)
	}
	if err := wc.Close(); err != nil {
		return "", fmt.Errorf("Writer.Close: %w", err)
	}

	return fmt.Sprintf("https://storage.googleapis.com/%s/%s", bucketName, objectName), nil
}

const targetSA = "crawler-runner@pathfinder-ai-web.iam.gserviceaccount.com"

// GenerateSignedURL creates a V4 signed URL using the specified Service Account.
func GenerateSignedURLV2(ctx context.Context, bucketName, objectName string, expirationHours int) (string, error) {
	// Initialize IAM Credentials client to handle remote signing
	iamService, err := iamcredentials.NewService(ctx)
	if err != nil {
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
			name := fmt.Sprintf("projects/-/serviceAccounts/%s", targetSA)

			rb := &iamcredentials.SignBlobRequest{
				Payload: base64.StdEncoding.EncodeToString(payload),
			}

			resp, err := iamService.Projects.ServiceAccounts.SignBlob(name, rb).Context(ctx).Do()
			if err != nil {
				return nil, fmt.Errorf("iam.SignBlob: %w", err)
			}

			// ✅ FIX: decode base64 → raw bytes
			decoded, err := base64.StdEncoding.DecodeString(resp.SignedBlob)
			if err != nil {
				return nil, fmt.Errorf("decode error: %w", err)
			}

			return decoded, nil
		},
	}

	// storage.SignedURL is a package-level function that doesn't strictly
	// require a storage.Client if you provide SignBytes.
	u, err := storage.SignedURL(bucketName, objectName, opts)
	log.Println("Signed URL: ", u)
	if err != nil {
		log.Println("Error in Signed URL: ", err)
		return "", fmt.Errorf("storage.SignedURL: %w", err)
	}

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

// DownloadFromGCS downloads an object from GCS to a local file path.
func DownloadFromGCS(ctx context.Context, bucketName, objectName, destPath string) error {
	client, err := storage.NewClient(ctx)
	if err != nil {
		return fmt.Errorf("storage.NewClient: %w", err)
	}
	defer client.Close()

	rc, err := client.Bucket(bucketName).Object(objectName).NewReader(ctx)
	if err != nil {
		return fmt.Errorf("NewReader: %w", err)
	}
	defer rc.Close()

	f, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("os.Create: %w", err)
	}
	defer f.Close()

	if _, err := io.Copy(f, rc); err != nil {
		return fmt.Errorf("io.Copy: %w", err)
	}
	return nil
}

// FindLatestUploadedObject searches for objects under the "uploads/" prefix
// that end with the provided filename and returns the most recently updated
// object's name. Returns empty string if none found.
func FindLatestUploadedObject(ctx context.Context, bucketName, fileName string) (string, error) {
	client, err := storage.NewClient(ctx)
	if err != nil {
		return "", fmt.Errorf("storage.NewClient: %w", err)
	}
	defer client.Close()

	query := &storage.Query{Prefix: "uploads/"}
	it := client.Bucket(bucketName).Objects(ctx, query)

	var latest string
	var latestTime time.Time
	for {
		attrs, err := it.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("object iteration failed: %w", err)
		}

		if strings.HasSuffix(attrs.Name, fileName) {
			if attrs.Updated.After(latestTime) {
				latestTime = attrs.Updated
				latest = attrs.Name
			}
		}
	}

	return latest, nil
}

// UploadBytesToGCS uploads raw bytes to a GCS object and returns the public URL.
// It does not require a local temporary file.
func UploadBytesToGCS(ctx context.Context, data []byte, bucketName, objectName string) (string, error) {
	client, err := storage.NewClient(ctx)
	if err != nil {
		return "", fmt.Errorf("storage.NewClient: %w", err)
	}
	defer client.Close()

	// Ensure bucket exists similar to UploadToGCS
	bucket := client.Bucket(bucketName)
	if _, err := bucket.Attrs(ctx); err != nil {
		projectID := os.Getenv("GOOGLE_CLOUD_PROJECT")
		if projectID == "" {
			return "", fmt.Errorf("GOOGLE_CLOUD_PROJECT environment variable is required to create bucket")
		}
		if createErr := bucket.Create(ctx, projectID, nil); createErr != nil {
			return "", fmt.Errorf("GCS: failed to check/create bucket %s: %w", bucketName, err)
		}
	}

	wc := bucket.Object(objectName).NewWriter(ctx)
	if _, err := wc.Write(data); err != nil {
		return "", fmt.Errorf("Writer.Write: %w", err)
	}
	if err := wc.Close(); err != nil {
		return "", fmt.Errorf("Writer.Close: %w", err)
	}

	return fmt.Sprintf("https://storage.googleapis.com/%s/%s", bucketName, objectName), nil
}
