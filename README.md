# S3 Tagging on GCS

A Go MVP that demonstrates S3 object tagging compatibility with Google Cloud Storage (GCS) using the AWS S3 Go SDK v1.

## Background

GCS lacks native S3 object tagging APIs (`PutObjectTagging`, `GetObjectTagging`). This project provides a workaround by using GCS custom metadata (`x-goog-meta-*` headers) as an alternative to S3 object tags. The AWS S3 SDK's `Metadata` field maps directly to these headers when targeting GCS's S3-compatible endpoint.

## What It Does

1. **Simple Upload** - Uses `PutObject` with metadata to simulate object tagging
2. **Multipart Upload** - Uses `CreateMultipartUpload` + `UploadPart` + `CompleteMultipartUpload` with metadata
3. **Tag Verification** - Uses `HeadObject` to read back and verify all tag metadata

## Prerequisites

- Go 1.21+
- A GCS bucket
- GCS HMAC keys (create at: GCP Console > Cloud Storage > Settings > Interoperability)

## Setup

1. Clone this repository:

```bash
git clone https://github.com/nonokangwei/s3tagging.git
cd s3tagging
```

2. Set environment variables:

```bash
export GCS_ACCESS_KEY_ID="your-hmac-access-key"
export GCS_SECRET_ACCESS_KEY="your-hmac-secret-key"
export GCS_BUCKET="your-gcs-bucket"
```

3. Run:

```bash
go run main.go
```

## How It Works

The AWS S3 SDK v1 client is configured to point at GCS's S3-compatible endpoint:

```go
sess, _ := session.NewSession(&aws.Config{
    Endpoint:         aws.String("https://storage.googleapis.com"),
    Region:           aws.String("auto"),
    Credentials:      credentials.NewStaticCredentials(accessKey, secretKey, ""),
    S3ForcePathStyle: aws.Bool(true),
})
```

Tags are passed as S3 metadata, which GCS stores as custom metadata:

```go
svc.PutObject(&s3.PutObjectInput{
    Bucket:   aws.String(bucket),
    Key:      aws.String(key),
    Body:     strings.NewReader(content),
    Metadata: map[string]*string{
        "tag-env":  aws.String("production"),
        "tag-team": aws.String("platform"),
    },
})
```

## Compatibility Notes

- GCS returns metadata keys in **title case** (e.g., `Tag-Env` instead of `tag-env`). Applications should use case-insensitive comparison when reading tags back.
- Multipart upload minimum part size is 5MB (same as S3).
- Metadata is set during `CreateMultipartUpload`, not during individual part uploads.
