// Package storage is the MinIO object store (Store, wrapping
// github.com/minio/minio-go/v7). The domains depend on the Backend
// interface, so MockBackend can stand in for local development without
// MinIO credentials (STORAGE_MOCK=true, see cmd/api). Store also
// implements integrations.Uploader, for article images.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/dsek-lth/web/apps/api/internal/tracing"
	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// folderPreserverObject is a placeholder object MinIO folder-creation UIs
// write so an otherwise-empty "folder" (prefix) stays visible. Listings
// leave it out.
const folderPreserverObject = "_folder-preserver"

// Backend is what the domains depend on: *Store, or MockBackend for local
// development without MinIO credentials (see cmd/api's STORAGE_MOCK).
// ErrNotFound is returned by Get for a key that doesn't exist.
var ErrNotFound = errors.New("storage: not found")

type Backend interface {
	Put(ctx context.Context, bucket, key string, data io.Reader, size int64) (string, error)
	List(ctx context.Context, bucket, prefix string, recursive bool) ([]Object, error)
	Get(ctx context.Context, bucket, key string) ([]byte, error)
	// Exists reports whether bucket/key is an object.
	Exists(ctx context.Context, bucket, key string) (bool, error)
	// Copy copies bucket/src to bucket/dst on the server.
	Copy(ctx context.Context, bucket, src, dst string) error
	Remove(ctx context.Context, bucket string, keys []string) error
	// Upload implements internal/integrations.Uploader.
	Upload(ctx context.Context, filename string, data io.Reader) (string, error)
}

// Config is everything needed to reach the MinIO instance, read from env
// vars already present in .env (MINIO_ENDPOINT, MINIO_PORT, MINIO_USE_SSL,
// MINIO_ROOT_USER, MINIO_ROOT_PASSWORD, PUBLIC_MINIO_BASE_URL) - see
// cmd/api.
type Config struct {
	Endpoint string
	UseSSL   bool
	// AccessKey/SecretKey are MINIO_ROOT_USER/MINIO_ROOT_PASSWORD.
	AccessKey string
	SecretKey string
	// BaseURL is PUBLIC_MINIO_BASE_URL, used to build public object URLs
	// (e.g. "https://files-sandbox.dsek.se") - no trailing slash.
	BaseURL string
	// ArticleImageBucket/Prefix are where Store.Upload (the
	// integrations.Uploader implementation used by article image upload)
	// stores files - see Upload's doc comment.
	ArticleImageBucket string
}

// Store is the real object store. Safe for concurrent use (minio.Client
// is).
type Store struct {
	client *minio.Client
	config Config
}

func New(config Config) (*Store, error) {
	transport, err := minio.DefaultTransport(config.UseSSL)
	if err != nil {
		return nil, fmt.Errorf("storage: minio transport: %w", err)
	}
	client, err := minio.New(config.Endpoint, &minio.Options{
		Creds:     credentials.NewStaticV4(config.AccessKey, config.SecretKey, ""),
		Secure:    config.UseSSL,
		Transport: tracing.Transport(transport),
	})
	if err != nil {
		return nil, fmt.Errorf("storage: connect to minio: %w", err)
	}
	return &Store{client: client, config: config}, nil
}

// Object is one listed file or (non-recursive) folder prefix.
type Object struct {
	// Key is the full object path within the bucket.
	Key          string
	Name         string
	Size         int64
	LastModified time.Time
	// IsDir is true for a common-prefix "folder" entry, which only a
	// non-recursive List returns.
	IsDir bool
	URL   string
}

// objectURL is the object's public URL, each path segment escaped so names
// with spaces or other characters a URL can't hold still link.
func (s *Store) objectURL(bucket, key string) string {
	segments := strings.Split(key, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return s.config.BaseURL + "/" + url.PathEscape(bucket) + "/" + strings.Join(segments, "/")
}

// List lists the objects under prefix (recursive or not), without the
// _folder-preserver placeholder, each with its public URL.
func (s *Store) List(ctx context.Context, bucket, prefix string, recursive bool) ([]Object, error) {
	var objects []Object
	for info := range s.client.ListObjects(ctx, bucket, minio.ListObjectsOptions{
		Prefix:    prefix,
		Recursive: recursive,
	}) {
		if info.Err != nil {
			return nil, fmt.Errorf("storage: list %s/%s: %w", bucket, prefix, info.Err)
		}
		if strings.HasSuffix(info.Key, "/") {
			// A common-prefix ("folder") entry from a non-recursive listing -
			// minio-go represents these as an ObjectInfo with only Key set,
			// to the prefix itself (always "/"-terminated).
			name := strings.TrimSuffix(info.Key, "/")
			objects = append(objects, Object{Key: info.Key, Name: path.Base(name), IsDir: true})
			continue
		}
		name := path.Base(info.Key)
		if name == folderPreserverObject {
			continue
		}
		objects = append(objects, Object{
			Key:          info.Key,
			Name:         name,
			Size:         info.Size,
			LastModified: info.LastModified,
			URL:          s.objectURL(bucket, info.Key),
		})
	}
	sort.Slice(objects, func(i, j int) bool { return objects[i].Key < objects[j].Key })
	return objects, nil
}

// Get fetches one object's whole content.
func (s *Store) Get(ctx context.Context, bucket, key string) ([]byte, error) {
	object, err := s.client.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("storage: get %s/%s: %w", bucket, key, err)
	}
	defer object.Close()
	data, err := io.ReadAll(object)
	if err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, fmt.Errorf("storage: %s/%s: %w", bucket, key, ErrNotFound)
		}
		return nil, fmt.Errorf("storage: read %s/%s: %w", bucket, key, err)
	}
	return data, nil
}

// Put uploads data as bucket/key and returns its public URL. size may be
// -1 if unknown (minio-go streams it in that case). The content type comes
// from the key's extension, so browsers open a PDF instead of downloading
// it.
func (s *Store) Put(
	ctx context.Context,
	bucket, key string,
	data io.Reader,
	size int64,
) (string, error) {
	_, err := s.client.PutObject(ctx, bucket, key, data, size, minio.PutObjectOptions{
		ContentType: mime.TypeByExtension(path.Ext(key)),
	})
	if err != nil {
		return "", fmt.Errorf("storage: put %s/%s: %w", bucket, key, err)
	}
	return s.objectURL(bucket, key), nil
}

func (s *Store) Exists(ctx context.Context, bucket, key string) (bool, error) {
	_, err := s.client.StatObject(ctx, bucket, key, minio.StatObjectOptions{})
	if err == nil {
		return true, nil
	}
	if minio.ToErrorResponse(err).Code == "NoSuchKey" {
		return false, nil
	}
	return false, fmt.Errorf("storage: stat %s/%s: %w", bucket, key, err)
}

func (s *Store) Copy(ctx context.Context, bucket, src, dst string) error {
	_, err := s.client.CopyObject(
		ctx,
		minio.CopyDestOptions{Bucket: bucket, Object: dst},
		minio.CopySrcOptions{Bucket: bucket, Object: src},
	)
	if err != nil {
		return fmt.Errorf("storage: copy %s/%s to %s: %w", bucket, src, dst, err)
	}
	return nil
}

// Remove deletes every given key from bucket in one batch call.
func (s *Store) Remove(ctx context.Context, bucket string, keys []string) error {
	objectsCh := make(chan minio.ObjectInfo)
	go func() {
		defer close(objectsCh)
		for _, key := range keys {
			objectsCh <- minio.ObjectInfo{Key: key}
		}
	}()
	for removeErr := range s.client.RemoveObjects(ctx, bucket, objectsCh, minio.RemoveObjectsOptions{}) {
		if removeErr.Err != nil {
			return fmt.Errorf(
				"storage: remove %s/%s: %w",
				bucket,
				removeErr.ObjectName,
				removeErr.Err,
			)
		}
	}
	return nil
}

// Upload implements internal/integrations.Uploader, for article images
// (internal/articles.Service.UploadImage). The other domains choose their
// own bucket and key and call Put directly.
func (s *Store) Upload(ctx context.Context, filename string, data io.Reader) (string, error) {
	key := "public/news/" + uuid.NewString() + "-" + SanitizeFilename(filename)
	return s.Put(ctx, s.config.ArticleImageBucket, key, data, -1)
}

var unsafeFullFilenameChars = regexp.MustCompile(`[^a-zA-Z0-9_åäöÅÄÖ.]`)

// sanitizeNamePart cleans a file's name (without its extension): it's
// kept as typed, unicode, spaces and dots included, except for path
// separators (they change where the object is stored), control characters
// and bidi controls (they hide or spoof how a name is displayed), and
// surrounding whitespace. A name that would be "." or ".." becomes "_".
func sanitizeNamePart(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "." || name == ".." {
		return "_"
	}
	return name
}

// ExtensionOf is the part of name after the last ".", unsanitized, or
// empty if there's no ".".
func ExtensionOf(filename string) string {
	i := strings.LastIndex(filename, ".")
	if i < 0 {
		return ""
	}
	return filename[i+1:]
}

// WithoutExtension is filename without the part from its last "." on, or
// all of it if there's no "." after its first character (".hidden" has no
// extension).
func WithoutExtension(filename string) string {
	i := strings.LastIndex(filename, ".")
	if i <= 0 {
		return filename
	}
	return filename[:i]
}

// PreparedFilename sanitizes name and appends originalFilename's
// extension.
func PreparedFilename(name, originalFilename string) string {
	return PreparedFilenameWithExt(name, ExtensionOf(originalFilename))
}

// PreparedFilenameWithExt is PreparedFilename with the extension given
// directly, for uploads stored in another format than they came in
// (internal/gallery re-encodes pictures).
func PreparedFilenameWithExt(name, ext string) string {
	return sanitizeNamePart(name) + "." + ext
}

// SanitizeFilename sanitizes a whole filename, extension included, for
// Store.Upload.
func SanitizeFilename(name string) string {
	name = strings.Join(strings.Fields(name), "_")
	return unsafeFullFilenameChars.ReplaceAllString(name, "")
}

var _ Backend = (*Store)(nil)

// MockBackend is a no-op Backend for local development without MinIO
// credentials (STORAGE_MOCK=true): every write is logged and stores
// nothing, every read is empty. The gallery and documents don't work with
// it.
type MockBackend struct{}

func (MockBackend) Put(
	_ context.Context,
	bucket, key string,
	_ io.Reader,
	_ int64,
) (string, error) {
	slog.Info("storage: STORAGE_MOCK - pretending to store", "bucket", bucket, "key", key)
	return "https://mock-storage.invalid/" + bucket + "/" + key, nil
}

func (MockBackend) List(_ context.Context, bucket, prefix string, _ bool) ([]Object, error) {
	slog.Info("storage: STORAGE_MOCK - pretending to list", "bucket", bucket, "prefix", prefix)
	return nil, nil
}

func (MockBackend) Get(_ context.Context, bucket, key string) ([]byte, error) {
	slog.Info("storage: STORAGE_MOCK - pretending to read", "bucket", bucket, "key", key)
	return nil, fmt.Errorf(
		"storage: STORAGE_MOCK has no object %s/%s: %w",
		bucket,
		key,
		ErrNotFound,
	)
}

func (MockBackend) Exists(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

func (MockBackend) Copy(_ context.Context, bucket, src, dst string) error {
	slog.Info(
		"storage: STORAGE_MOCK - pretending to copy",
		"bucket", bucket, "src", src, "dst", dst,
	)
	return nil
}

func (MockBackend) Remove(_ context.Context, bucket string, keys []string) error {
	slog.Info("storage: STORAGE_MOCK - pretending to remove", "bucket", bucket, "count", len(keys))
	return nil
}

func (MockBackend) Upload(_ context.Context, filename string, _ io.Reader) (string, error) {
	url := "https://mock-storage.invalid/" + filename
	slog.Info("storage: STORAGE_MOCK - pretending to store", "file", filename, "url", url)
	return url, nil
}

var _ Backend = MockBackend{}
