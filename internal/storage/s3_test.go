package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestS3CoverKeys(t *testing.T) {
	key := strings.Repeat("ab", 32)
	for _, tc := range []struct{ prefix, key, want string }{
		{"", key, "covers/" + key},
		{"", key + ".thumb", "covers/" + key + ".thumb"},
		{"library", key, "library/covers/" + key},
		{"library", key + ".thumb", "library/covers/" + key + ".thumb"},
	} {
		s := &S3{prefix: tc.prefix}
		got, err := s.key(tc.key)
		if err != nil || got != tc.want {
			t.Fatalf("prefix %q: got %q, error %v", tc.prefix, got, err)
		}
	}
}

// TestS3 runs against RustFS (an S3-compatible server) started in a memory-capped container, or
// against any endpoint given by the environment (MinIO, Garage, AWS):
//
//	BIBLISANN_TEST_S3_ENDPOINT=host:9000 BIBLISANN_TEST_S3_BUCKET=b BIBLISANN_TEST_S3_ACCESS_KEY=k \
//	BIBLISANN_TEST_S3_SECRET_KEY=s go test ./internal/storage
func TestS3(t *testing.T) {
	ctx := context.Background()
	var nonce, rootNonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := rand.Read(rootNonce[:]); err != nil {
		t.Fatal(err)
	}
	cfg := S3Config{Endpoint: os.Getenv("BIBLISANN_TEST_S3_ENDPOINT"), Bucket: os.Getenv("BIBLISANN_TEST_S3_BUCKET"),
		AccessKey: os.Getenv("BIBLISANN_TEST_S3_ACCESS_KEY"), SecretKey: os.Getenv("BIBLISANN_TEST_S3_SECRET_KEY"),
		UseSSL: os.Getenv("BIBLISANN_TEST_S3_SSL") == "1", Prefix: "biblisann-test/" + hex.EncodeToString(nonce[:])}
	if cfg.Endpoint == "" {
		if testing.Short() {
			t.Skip("integration test: needs Docker")
		}
		testcontainers.SkipIfProviderIsNotHealthy(t)
		ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{Started: true, ContainerRequest: testcontainers.ContainerRequest{
			Image:        "rustfs/rustfs:1.0.6",
			ExposedPorts: []string{"9000/tcp"},
			Env:          map[string]string{"RUSTFS_ACCESS_KEY": "biblisann-test", "RUSTFS_SECRET_KEY": "biblisann-test-secret"},
			// Small and bounded: this host may have little RAM and no swap.
			HostConfigModifier: func(hc *container.HostConfig) { hc.Memory = 384 << 20; hc.MemorySwap = 384 << 20 },
			WaitingFor:         wait.ForListeningPort("9000/tcp").WithStartupTimeout(90 * time.Second),
		}})
		if err != nil {
			t.Fatal(err)
		}
		testcontainers.CleanupContainer(t, ctr)
		ep, err := ctr.PortEndpoint(ctx, "9000/tcp", "")
		if err != nil {
			t.Fatal(err)
		}
		cfg.Endpoint, cfg.Bucket, cfg.AccessKey, cfg.SecretKey = ep, "covers", "biblisann-test", "biblisann-test-secret"
		admin, err := minio.New(ep, &minio.Options{Creds: credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, "")})
		if err != nil {
			t.Fatal(err)
		}
		var mkErr error
		for range 30 { // the port opens before the object layer is ready
			if mkErr = admin.MakeBucket(ctx, cfg.Bucket, minio.MakeBucketOptions{}); mkErr == nil {
				break
			}
			time.Sleep(time.Second)
		}
		if mkErr != nil {
			t.Fatal(mkErr)
		}
	}
	s, err := NewS3(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// A random per-run namespace and random root keys keep external buckets isolated. Check
	// they are empty before registering cleanup, so pre-existing objects are never deleted.
	for o := range s.c.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: s.prefix + "/", Recursive: true}) {
		if o.Err != nil {
			t.Fatal(o.Err)
		}
		t.Fatal("random test prefix already exists")
	}
	rootKey := hex.EncodeToString(rootNonce[:])
	for _, variant := range []string{rootKey, rootKey + ".thumb"} {
		_, err := s.c.StatObject(ctx, s.bucket, "covers/"+variant, minio.StatObjectOptions{})
		if err == nil {
			t.Fatal("random test key already exists")
		}
		if minio.ToErrorResponse(err).Code != "NoSuchKey" {
			t.Fatal(err)
		}
	}
	key := strings.Repeat("cd", 32)
	localKey := strings.Repeat("ef", 32)
	unknown := s.prefix + "/other-file"
	cleanupKeys := []string{unknown, s.prefix + "/" + key, s.prefix + "/covers/" + key,
		s.prefix + "/covers/" + key + ".thumb", s.prefix + "/covers/" + localKey,
		"covers/" + rootKey, "covers/" + rootKey + ".thumb"}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for _, object := range cleanupKeys {
			if err := s.c.RemoveObject(cleanup, s.bucket, object, minio.RemoveObjectOptions{}); err != nil {
				t.Errorf("remove test object: %v", err)
			}
		}
	})
	if err := s.ValidateFileData(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.c.PutObject(ctx, s.bucket, unknown, strings.NewReader("x"), 1, minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateFileData(ctx); err == nil {
		t.Fatal("unsupported object accepted")
	}
	if err := s.c.RemoveObject(ctx, s.bucket, unknown, minio.RemoveObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing key: %v", err)
	}
	if err := s.Put(ctx, key, []byte("blob")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.c.StatObject(ctx, s.bucket, s.prefix+"/covers/"+key, minio.StatObjectOptions{}); err != nil {
		t.Fatalf("namespaced full object: %v", err)
	}
	if err := s.Put(ctx, key+".thumb", []byte("thumbnail")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.c.StatObject(ctx, s.bucket, s.prefix+"/covers/"+key+".thumb", minio.StatObjectOptions{}); err != nil {
		t.Fatalf("namespaced thumbnail: %v", err)
	}
	if err := s.ValidateFileData(ctx); err != nil {
		t.Fatalf("valid namespace rejected: %v", err)
	}
	r, err := s.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	_ = r.Close()
	if string(b) != "blob" {
		t.Errorf("content %q", b)
	}
	keys, _ := s.List(ctx)
	if len(keys) != 2 {
		t.Errorf("list: %v", keys)
	}
	if err := s.Put(ctx, "../evil", []byte("x")); err == nil {
		t.Error("bad key accepted")
	}
	// local -> s3 migration
	local, _ := NewLocal(t.TempDir())
	_ = local.Put(ctx, localKey, []byte("from local"))
	if n, err := Copy(ctx, local, s); err != nil || n != 1 {
		t.Errorf("migrate: %d %v", n, err)
	}
	back, _ := NewLocal(t.TempDir())
	if n, err := Copy(ctx, s, back); err != nil || n != 3 {
		t.Fatalf("reverse migration: %d %v", n, err)
	}
	if _, err := s.c.PutObject(ctx, s.bucket, s.prefix+"/"+key, strings.NewReader("old"), 3, minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateFileData(ctx); err == nil {
		t.Fatal("legacy flat object accepted for migration")
	}
	if err := s.c.RemoveObject(ctx, s.bucket, s.prefix+"/"+key, minio.RemoveObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted object still exists: %v", err)
	}
	if err := s.Delete(ctx, key+".thumb"); err != nil {
		t.Fatal(err)
	}
	// The empty configured prefix also uses a covers/ namespace.
	root := *s
	root.prefix = ""
	for _, variant := range []string{rootKey, rootKey + ".thumb"} {
		if err := root.Put(ctx, variant, []byte("root")); err != nil {
			t.Fatal(err)
		}
		if _, err := root.c.StatObject(ctx, root.bucket, "covers/"+variant, minio.StatObjectOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	rootKeys, err := root.List(ctx)
	if err != nil || !slices.Contains(rootKeys, rootKey) || !slices.Contains(rootKeys, rootKey+".thumb") {
		t.Fatalf("root list: %v, %v", rootKeys, err)
	}
	for _, variant := range []string{rootKey, rootKey + ".thumb"} {
		if err := root.Delete(ctx, variant); err != nil {
			t.Fatal(err)
		}
	}
}
