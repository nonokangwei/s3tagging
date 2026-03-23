package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"
)

const (
	gcsEndpoint = "https://storage.googleapis.com"
	region      = "auto"
)

func main() {
	accessKey := os.Getenv("GCS_ACCESS_KEY_ID")
	secretKey := os.Getenv("GCS_SECRET_ACCESS_KEY")
	bucket := os.Getenv("GCS_BUCKET")

	if accessKey == "" || secretKey == "" || bucket == "" {
		log.Fatal("Please set GCS_ACCESS_KEY_ID, GCS_SECRET_ACCESS_KEY, and GCS_BUCKET environment variables")
	}

	svc := newS3Client(accessKey, secretKey)

	// Step 1: Simple upload with tagging metadata
	simpleKey := "test-simple-tagging.txt"
	simpleTags := map[string]*string{
		"tag-env":  aws.String("production"),
		"tag-team": aws.String("platform"),
	}
	simpleUpload(svc, bucket, simpleKey, "Hello from S3 tagging test!", simpleTags)
	verifyTags(svc, bucket, simpleKey, simpleTags)

	// Step 2: Multipart upload with tagging metadata
	multipartKey := "test-multipart-tagging.bin"
	multipartTags := map[string]*string{
		"tag-project": aws.String("s3tagging"),
		"tag-stage":   aws.String("dev"),
	}
	multipartUpload(svc, bucket, multipartKey, multipartTags)
	verifyTags(svc, bucket, multipartKey, multipartTags)

	fmt.Println("\n=== All tests completed ===")
}

func newS3Client(accessKey, secretKey string) *s3.S3 {
	sess, err := session.NewSession(&aws.Config{
		Endpoint:         aws.String(gcsEndpoint),
		Region:           aws.String(region),
		Credentials:      credentials.NewStaticCredentials(accessKey, secretKey, ""),
		S3ForcePathStyle: aws.Bool(true),
	})
	if err != nil {
		log.Fatalf("Failed to create session: %v", err)
	}
	return s3.New(sess)
}

func simpleUpload(svc *s3.S3, bucket, key, content string, tags map[string]*string) {
	fmt.Println("\n=== Simple Upload with Tagging ===")
	fmt.Printf("Uploading object: %s\n", key)
	for k, v := range tags {
		fmt.Printf("  Tag: %s = %s\n", k, *v)
	}

	_, err := svc.PutObject(&s3.PutObjectInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		Body:     strings.NewReader(content),
		Metadata: tags,
	})
	if err != nil {
		log.Fatalf("Simple upload failed: %v", err)
	}
	fmt.Println("Upload successful.")
}

func multipartUpload(svc *s3.S3, bucket, key string, tags map[string]*string) {
	fmt.Println("\n=== Multipart Upload with Tagging ===")
	fmt.Printf("Uploading object: %s\n", key)
	for k, v := range tags {
		fmt.Printf("  Tag: %s = %s\n", k, *v)
	}

	// Create multipart upload with metadata (tagging)
	createResp, err := svc.CreateMultipartUpload(&s3.CreateMultipartUploadInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		Metadata: tags,
	})
	if err != nil {
		log.Fatalf("CreateMultipartUpload failed: %v", err)
	}
	uploadID := createResp.UploadId

	// Generate two 5MB parts (minimum part size for S3/GCS)
	partSize := 5 * 1024 * 1024
	var completedParts []*s3.CompletedPart

	for partNum := int64(1); partNum <= 2; partNum++ {
		data := make([]byte, partSize)
		rand.Read(data)

		uploadResp, err := svc.UploadPart(&s3.UploadPartInput{
			Bucket:     aws.String(bucket),
			Key:        aws.String(key),
			UploadId:   uploadID,
			PartNumber: aws.Int64(partNum),
			Body:       bytes.NewReader(data),
		})
		if err != nil {
			// Abort on failure
			svc.AbortMultipartUpload(&s3.AbortMultipartUploadInput{
				Bucket:   aws.String(bucket),
				Key:      aws.String(key),
				UploadId: uploadID,
			})
			log.Fatalf("UploadPart %d failed: %v", partNum, err)
		}
		fmt.Printf("  Part %d uploaded (ETag: %s)\n", partNum, *uploadResp.ETag)

		completedParts = append(completedParts, &s3.CompletedPart{
			ETag:       uploadResp.ETag,
			PartNumber: aws.Int64(partNum),
		})
	}

	// Complete multipart upload
	_, err = svc.CompleteMultipartUpload(&s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		UploadId: uploadID,
		MultipartUpload: &s3.CompletedMultipartUpload{
			Parts: completedParts,
		},
	})
	if err != nil {
		log.Fatalf("CompleteMultipartUpload failed: %v", err)
	}
	fmt.Println("Multipart upload successful.")
}

func verifyTags(svc *s3.S3, bucket, key string, expectedTags map[string]*string) {
	fmt.Printf("\n=== Verify Tags (HeadObject): %s ===\n", key)

	resp, err := svc.HeadObject(&s3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		log.Fatalf("HeadObject failed: %v", err)
	}

	// Build a case-insensitive lookup of returned metadata,
	// because GCS returns metadata keys in title case (e.g. "Tag-Env")
	// while we set them in lowercase (e.g. "tag-env").
	metadataLower := make(map[string]string, len(resp.Metadata))
	for k, v := range resp.Metadata {
		metadataLower[strings.ToLower(k)] = *v
	}

	allMatch := true
	for k, expectedVal := range expectedTags {
		actualVal, ok := metadataLower[strings.ToLower(k)]
		if !ok {
			fmt.Printf("  MISSING: %s (expected: %s)\n", k, *expectedVal)
			allMatch = false
		} else if actualVal != *expectedVal {
			fmt.Printf("  MISMATCH: %s = %s (expected: %s)\n", k, actualVal, *expectedVal)
			allMatch = false
		} else {
			fmt.Printf("  OK: %s = %s\n", k, actualVal)
		}
	}

	if allMatch {
		fmt.Println("Verification PASSED.")
	} else {
		fmt.Println("Verification FAILED.")
		os.Exit(1)
	}
}
