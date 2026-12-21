/*
 * Copyright 2025 coze-dev Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * This file has been modified by newcoze Authors ("newcoze Modifications").
 * All newcoze Modifications are Copyright 2026 newcoze Authors.
 */

package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/newcoze/newcoze/backend/infra/imagex"
	"github.com/newcoze/newcoze/backend/infra/storage"
	"github.com/newcoze/newcoze/backend/pkg/logs"
	"github.com/newcoze/newcoze/backend/pkg/taskgroup"
)

// ClientConfig configures an S3-compatible object storage backend
// (AWS S3, Alibaba OSS, MinIO, Cloudflare R2, Volcengine TOS, etc.).
type ClientConfig struct {
	AccessKey        string
	SecretKey        string
	Bucket           string
	Endpoint         string
	Region           string
	ForcePathStyle   bool
	SkipBucketCheck  bool
	UploadHTTPScheme string
}

// Client implements both storage.Storage and imagex.ImageX on a single S3 client.
type Client struct {
	client           *s3.Client
	bucketName       string
	uploadHTTPScheme string
}

var (
	_ storage.Storage = (*Client)(nil)
	_ imagex.ImageX   = (*Client)(nil)
)

func New(ctx context.Context, ak, sk, bucketName, endpoint, region string) (*Client, error) {
	return NewWithConfig(ctx, ClientConfig{
		AccessKey: ak,
		SecretKey: sk,
		Bucket:    bucketName,
		Endpoint:  endpoint,
		Region:    region,
	})
}

func NewWithConfig(ctx context.Context, c ClientConfig) (*Client, error) {
	if strings.TrimSpace(c.Bucket) == "" {
		return nil, fmt.Errorf("[s3] bucket is required")
	}
	if strings.TrimSpace(c.AccessKey) == "" || strings.TrimSpace(c.SecretKey) == "" {
		return nil, fmt.Errorf("[s3] access_key and secret_key are required")
	}
	signingRegion := strings.TrimSpace(c.Region)
	if signingRegion == "" {
		signingRegion = "us-east-1"
	}
	endpoint := strings.TrimSpace(c.Endpoint)

	creds := credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, "")
	awsCfg, err := config.LoadDefaultConfig(
		ctx,
		config.WithCredentialsProvider(creds),
		config.WithRegion(signingRegion),
	)
	if err != nil {
		return nil, fmt.Errorf("[s3] init config failed (bucket=%s endpoint=%s region=%s): %w", c.Bucket, endpoint, signingRegion, err)
	}

	s3Cli := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		o.UsePathStyle = c.ForcePathStyle
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	})

	scheme := strings.ToLower(strings.TrimSpace(c.UploadHTTPScheme))
	if scheme == "" {
		scheme = "https"
	}

	t := &Client{
		client:           s3Cli,
		bucketName:       c.Bucket,
		uploadHTTPScheme: scheme,
	}

	if !c.SkipBucketCheck {
		if err := t.CheckAndCreateBucket(ctx); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func (t *Client) CheckAndCreateBucket(ctx context.Context) error {
	_, err := t.client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(t.bucketName),
	})
	if err == nil {
		return nil
	}

	var notFound *types.NotFound
	var noSuchBucket *types.NoSuchBucket
	if errors.As(err, &notFound) || errors.As(err, &noSuchBucket) || strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "NotFound") {
		_, createErr := t.client.CreateBucket(ctx, &s3.CreateBucketInput{
			Bucket: aws.String(t.bucketName),
		})
		if createErr != nil {
			return fmt.Errorf("[s3] create bucket %q failed: %w", t.bucketName, createErr)
		}
		return nil
	}
	return fmt.Errorf("[s3] head bucket %q failed: %w", t.bucketName, err)
}

func (t *Client) PutObject(ctx context.Context, objectKey string, content []byte, opts ...storage.PutOptFn) error {
	return t.PutObjectWithReader(ctx, objectKey, bytes.NewReader(content), opts...)
}

func (t *Client) PutObjectWithReader(ctx context.Context, objectKey string, content io.Reader, opts ...storage.PutOptFn) error {
	option := storage.PutOption{}
	for _, opt := range opts {
		opt(&option)
	}

	input := &s3.PutObjectInput{
		Bucket: aws.String(t.bucketName),
		Key:    aws.String(objectKey),
		Body:   content,
	}
	if option.ContentType != nil {
		input.ContentType = option.ContentType
	}
	if option.ContentDisposition != nil {
		input.ContentDisposition = option.ContentDisposition
	}
	if option.ContentEncoding != nil {
		input.ContentEncoding = option.ContentEncoding
	}
	if option.ContentLanguage != nil {
		input.ContentLanguage = option.ContentLanguage
	}
	if option.Expires != nil {
		input.Expires = option.Expires
	}
	if len(option.Tagging) > 0 {
		q := url.Values{}
		for k, v := range option.Tagging {
			q.Set(k, v)
		}
		input.Tagging = aws.String(q.Encode())
	}

	_, err := t.client.PutObject(ctx, input)
	return err
}

func (t *Client) GetObject(ctx context.Context, objectKey string) ([]byte, error) {
	result, err := t.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(t.bucketName),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		var noSuchKey *types.NoSuchKey
		if errors.As(err, &noSuchKey) {
			return nil, storage.ErrObjectNotFound
		}
		return nil, err
	}
	defer func() {
		if cErr := result.Body.Close(); cErr != nil {
			logs.CtxErrorf(ctx, "close s3 body failed: %v", cErr)
		}
	}()
	return io.ReadAll(result.Body)
}

func (t *Client) DeleteObject(ctx context.Context, objectKey string) error {
	_, err := t.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(t.bucketName),
		Key:    aws.String(objectKey),
	})
	return err
}

func (t *Client) GetObjectUrl(ctx context.Context, objectKey string, opts ...storage.GetOptFn) (string, error) {
	opt := storage.GetOption{}
	for _, optFn := range opts {
		optFn(&opt)
	}
	expire := opt.Expire
	if expire <= 0 {
		expire = 7 * 24 * 60 * 60
	}
	presignClient := s3.NewPresignClient(t.client)
	req, err := presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(t.bucketName),
		Key:    aws.String(objectKey),
	}, s3.WithPresignExpires(time.Duration(expire)*time.Second))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

func (t *Client) ListAllObjects(ctx context.Context, prefix string, opts ...storage.GetOptFn) ([]*storage.FileInfo, error) {
	const defaultPageSize = 1000
	var out []*storage.FileInfo
	cursor := ""
	for {
		res, err := t.ListObjectsPaginated(ctx, &storage.ListObjectsPaginatedInput{
			Prefix:   prefix,
			PageSize: defaultPageSize,
			Cursor:   cursor,
		}, opts...)
		if err != nil {
			return nil, err
		}
		out = append(out, res.Files...)
		if !res.IsTruncated {
			break
		}
		cursor = res.Cursor
	}
	return out, nil
}

func (t *Client) ListObjectsPaginated(ctx context.Context, input *storage.ListObjectsPaginatedInput, opts ...storage.GetOptFn) (*storage.ListObjectsPaginatedOutput, error) {
	if input == nil {
		return nil, fmt.Errorf("input cannot be nil")
	}
	if input.PageSize <= 0 {
		return nil, fmt.Errorf("page size must be positive")
	}
	opt := storage.GetOption{}
	for _, optFn := range opts {
		optFn(&opt)
	}

	req := &s3.ListObjectsV2Input{
		Bucket:  aws.String(t.bucketName),
		Prefix:  aws.String(input.Prefix),
		MaxKeys: aws.Int32(int32(input.PageSize)),
	}
	if input.Cursor != "" {
		req.ContinuationToken = aws.String(input.Cursor)
	}

	resp, err := t.client.ListObjectsV2(ctx, req)
	if err != nil {
		return nil, err
	}

	files := make([]*storage.FileInfo, 0, len(resp.Contents))
	for _, obj := range resp.Contents {
		files = append(files, &storage.FileInfo{
			Key:          aws.ToString(obj.Key),
			LastModified: aws.ToTime(obj.LastModified),
			ETag:         aws.ToString(obj.ETag),
			Size:         aws.ToInt64(obj.Size),
		})
	}

	if opt.WithTagging || opt.WithURL {
		tg := taskgroup.NewTaskGroup(ctx, 5)
		for _, f := range files {
			fi := f
			tg.Go(func() error {
				if opt.WithTagging {
					tagging, err := t.client.GetObjectTagging(ctx, &s3.GetObjectTaggingInput{
						Bucket: aws.String(t.bucketName),
						Key:    aws.String(fi.Key),
					})
					if err == nil {
						fi.Tagging = tagsToMap(tagging.TagSet)
					}
				}
				if opt.WithURL {
					u, err := t.GetObjectUrl(ctx, fi.Key, opts...)
					if err != nil {
						return err
					}
					fi.URL = u
				}
				return nil
			})
		}
		if err := tg.Wait(); err != nil {
			return nil, err
		}
	}

	return &storage.ListObjectsPaginatedOutput{
		Files:       files,
		Cursor:      aws.ToString(resp.NextContinuationToken),
		IsTruncated: aws.ToBool(resp.IsTruncated),
	}, nil
}

func (t *Client) HeadObject(ctx context.Context, objectKey string, opts ...storage.GetOptFn) (*storage.FileInfo, error) {
	resp, err := t.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(t.bucketName),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		var notFound *types.NotFound
		if errors.As(err, &notFound) {
			return nil, storage.ErrObjectNotFound
		}
		return nil, err
	}

	f := &storage.FileInfo{
		Key:          objectKey,
		LastModified: aws.ToTime(resp.LastModified),
		ETag:         aws.ToString(resp.ETag),
		Size:         aws.ToInt64(resp.ContentLength),
	}

	opt := storage.GetOption{}
	for _, optFn := range opts {
		optFn(&opt)
	}
	if opt.WithTagging {
		tagging, err := t.client.GetObjectTagging(ctx, &s3.GetObjectTaggingInput{
			Bucket: aws.String(t.bucketName),
			Key:    aws.String(objectKey),
		})
		if err != nil {
			return nil, err
		}
		f.Tagging = tagsToMap(tagging.TagSet)
	}
	if opt.WithURL {
		f.URL, err = t.GetObjectUrl(ctx, objectKey, opts...)
		if err != nil {
			return nil, err
		}
	}
	return f, nil
}

func tagsToMap(tags []types.Tag) map[string]string {
	if len(tags) == 0 {
		return nil
	}
	m := make(map[string]string, len(tags))
	for _, tag := range tags {
		if tag.Key != nil && tag.Value != nil {
			m[*tag.Key] = *tag.Value
		}
	}
	return m
}
