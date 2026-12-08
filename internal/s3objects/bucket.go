package s3objects

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/eleonorayaya/utena/internal/artifact"
	"github.com/eleonorayaya/utena/internal/config"
)

var _ artifact.Objects = (*Bucket)(nil)

type Bucket struct {
	client  *minio.Client
	bucket  string
	prefix  string
	timeout time.Duration
}

func New(s config.Artifacts, transport http.RoundTripper) (*Bucket, error) {
	u, err := url.Parse(s.S3Endpoint)
	if err != nil {
		return nil, fmt.Errorf("artifacts.s3_endpoint: %w", err)
	}
	lookup := minio.BucketLookupDNS
	if s.PathStyleValue() {
		lookup = minio.BucketLookupPath
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(s.AccessKeyID, s.SecretAccessKey, ""),
		Secure:       u.Scheme == "https",
		Region:       s.S3Region,
		BucketLookup: lookup,
		Transport:    transport,
	})
	if err != nil {
		return nil, fmt.Errorf("artifacts: %w", err)
	}
	return &Bucket{client: client, bucket: s.S3Bucket, prefix: s.S3Prefix, timeout: s.TimeoutValue()}, nil
}

func (b *Bucket) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	_, err := b.client.PutObject(ctx, b.bucket, b.prefix+key, r, size, minio.PutObjectOptions{ContentType: contentType, DisableMultipart: true})
	if err != nil {
		return fmt.Errorf("put %s: %w", b.prefix+key, err)
	}
	return nil
}

func (b *Bucket) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	obj, err := b.client.GetObject(ctx, b.bucket, b.prefix+key, minio.GetObjectOptions{})
	if err == nil {
		_, err = obj.Stat()
	}
	if err != nil {
		cancel()
		if missing(err) {
			return nil, artifact.ErrNoObject
		}
		return nil, fmt.Errorf("get %s: %w", b.prefix+key, err)
	}
	return &object{Object: obj, cancel: cancel}, nil
}

type object struct {
	*minio.Object
	cancel context.CancelFunc
}

func (o *object) Close() error {
	err := o.Object.Close()
	o.cancel()
	return err
}

func (b *Bucket) Delete(ctx context.Context, key string) error {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	err := b.client.RemoveObject(ctx, b.bucket, b.prefix+key, minio.RemoveObjectOptions{})
	if err != nil && !missing(err) {
		return fmt.Errorf("delete %s: %w", b.prefix+key, err)
	}
	return nil
}

const readyTimeout = 5 * time.Second

func (b *Bucket) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, min(b.timeout, readyTimeout))
	defer cancel()
	ok, err := b.client.BucketExists(ctx, b.bucket)
	if err != nil {
		return fmt.Errorf("reach the artifact bucket: %w", err)
	}
	if !ok {
		return errors.New("the artifact bucket does not exist")
	}
	return nil
}

func missing(err error) bool {
	resp := minio.ToErrorResponse(err)
	return resp.Code == "NoSuchKey" || resp.StatusCode == http.StatusNotFound
}
