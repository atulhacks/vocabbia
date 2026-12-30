// Package storage keeps audio files, in any S3-compatible service or in a local folder.
package storage

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Store holds files by key. Open answers fs.ErrNotExist for a file that is not there.
type Store interface {
	Put(ctx context.Context, key, contentType string, body io.Reader, size int64) error
	Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, key string) error
	Check(ctx context.Context) error // whether files can be saved right now
}

// Settings choose where files go. All empty means nowhere: features that need files say so.
type Settings struct {
	Endpoint  string `env:"S3_ENDPOINT"` // for example https://<account>.r2.cloudflarestorage.com
	Region    string `env:"S3_REGION" envDefault:"auto"`
	Bucket    string `env:"S3_BUCKET"`
	AccessKey string `env:"S3_ACCESS_KEY_ID"`
	SecretKey string `env:"S3_SECRET_ACCESS_KEY"`
	Folder    string `env:"STORAGE_FOLDER"` // development only
}

// New returns nil when no storage is set up.
func New(s Settings) (Store, error) {
	if s.Folder != "" {
		return folder(s.Folder), os.MkdirAll(s.Folder, 0o700)
	}
	if s.Bucket == "" {
		return nil, nil
	}
	address, err := url.Parse(s.Endpoint)
	if err != nil || address.Host == "" || s.AccessKey == "" || s.SecretKey == "" {
		return nil, errors.New("S3_BUCKET is set, so S3_ENDPOINT, S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY are needed too")
	}
	client, err := minio.New(address.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(s.AccessKey, s.SecretKey, ""),
		Secure: address.Scheme == "https",
		Region: s.Region,
	})
	if err != nil {
		return nil, err
	}
	return &bucket{client, s.Bucket}, nil
}

type bucket struct {
	client *minio.Client
	name   string
}

func (b *bucket) Put(ctx context.Context, key, contentType string, body io.Reader, size int64) error {
	_, err := b.client.PutObject(ctx, b.name, key, body, size, minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (b *bucket) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	object, err := b.client.GetObject(ctx, b.name, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := object.Stat(); err != nil {
		_ = object.Close()
		if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
			return nil, fs.ErrNotExist
		}
		return nil, err
	}
	return object, nil
}

func (b *bucket) Delete(ctx context.Context, key string) error {
	return b.client.RemoveObject(ctx, b.name, key, minio.RemoveObjectOptions{})
}

// Check saves a tiny file, because a key can be good for reading only.
func (b *bucket) Check(ctx context.Context) error { return check(ctx, b) }

func check(ctx context.Context, s Store) error {
	const word = "ok"
	return s.Put(ctx, "check.txt", "text/plain", strings.NewReader(word), int64(len(word)))
}

type folder string

func (f folder) Check(ctx context.Context) error { return check(ctx, f) }

func (f folder) Put(_ context.Context, key, _ string, body io.Reader, _ int64) error {
	path := f.path(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.Create(path) //nolint:gosec // Keys are made by us, never by customers.
	if err != nil {
		return err
	}
	_, err = io.Copy(file, body)
	return errors.Join(err, file.Close())
}

func (f folder) Open(_ context.Context, key string) (io.ReadSeekCloser, error) {
	return os.Open(f.path(key))
}

func (f folder) Delete(_ context.Context, key string) error {
	if err := os.Remove(f.path(key)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (f folder) path(key string) string { return filepath.Join(string(f), filepath.FromSlash(key)) }
