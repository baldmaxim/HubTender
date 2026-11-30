package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestStorageBuildKey(t *testing.T) {
	tests := []struct {
		name                          string
		prefix, area, scope, file, id string
		want                          string
	}{
		{"default prefix", "", AreaQAAttachments, "123", "План.PDF", "u1", "hubtender/qa-attachments/123/u1.pdf"},
		{"custom prefix without slash", "custom", AreaObjectDocuments, "obj-1", "a.jpeg", "u2", "custom/object-documents/obj-1/u2.jpeg"},
		{"prefix with slashes", "/p/q//", AreaQASources, "1", "x.xlsx", "u3", "p/q/qa-sources/1/u3.xlsx"},
		{"scope sanitized", "", AreaQAPackages, "12/3 а?#", "", "u4", "hubtender/qa-packages/12_3____/u4"},
		{"empty scope", "", AreaObjectPhotos, "  ", "x.png", "u5", "hubtender/object-photos/_/u5.png"},
		{"bad ext dropped", "", AreaQAAttachments, "1", "a.<script>", "u6", "hubtender/qa-attachments/1/u6"},
		{"long ext dropped", "", AreaQAAttachments, "1", "a.abcdefghijkl", "u7", "hubtender/qa-attachments/1/u7"},
		{"windows path", "", AreaQAAttachments, "1", `C:\dir\Doc.XLSX`, "u8", "hubtender/qa-attachments/1/u8.xlsx"},
		{"thumb area", "", AreaObjectPhotoThumbs, "abc", "", "u9", "hubtender/object-photo-thumbs/abc/u9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BuildKey(tt.prefix, tt.area, tt.scope, tt.file, tt.id); got != tt.want {
				t.Fatalf("BuildKey = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStorageNewKeyUnique(t *testing.T) {
	s := New(nil, "")
	a, b := s.NewKey(AreaQAAttachments, "1", "a.pdf"), s.NewKey(AreaQAAttachments, "1", "a.pdf")
	if a == b || !strings.HasPrefix(a, "hubtender/qa-attachments/1/") || !strings.HasSuffix(a, ".pdf") {
		t.Fatalf("ключи: %q, %q", a, b)
	}
}

func TestStorageSelectionByConfig(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		cfg  Config
		want bool
	}{
		{"empty", Config{}, false},
		{"no keys", Config{Bucket: "b"}, false},
		{"no secret", Config{Bucket: "b", AccessKey: "a"}, false},
		{"no bucket", Config{AccessKey: "a", SecretKey: "s"}, false},
		{"all set", Config{Bucket: "b", AccessKey: "a", SecretKey: "s", Endpoint: "http://127.0.0.1:1"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, err := NewFromConfig(ctx, tt.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if st.Enabled() != tt.want {
				t.Fatalf("Enabled = %v, want %v", st.Enabled(), tt.want)
			}
			if !tt.want && st != nil {
				t.Fatal("выключенный S3 должен давать nil")
			}
		})
	}
	var nilStore *Storage
	if nilStore.Enabled() || nilStore.Prefix() != "" {
		t.Fatal("nil Storage не должен быть включён")
	}
	nilStore.DeleteQuiet("k") // не паникует
	if _, err := nilStore.ReadAll(ctx, "k"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("ReadAll на выключенном S3: %v", err)
	}
}

func TestStorageNormalizePrefix(t *testing.T) {
	for in, want := range map[string]string{"": "hubtender/", "  ": "hubtender/", "hubtender/": "hubtender/", "/a/b/": "a/b/", "x": "x/"} {
		if got := NormalizePrefix(in); got != want {
			t.Errorf("NormalizePrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

// memStore — in-memory FileStore для проверки хелперов без сети.
type memStore struct{ m map[string][]byte }

func (s *memStore) Put(_ context.Context, key, _ string, r io.Reader, _ int64) error {
	b, _ := io.ReadAll(r)
	s.m[key] = b
	return nil
}
func (s *memStore) Get(_ context.Context, key string) (io.ReadCloser, int64, string, error) {
	b, ok := s.m[key]
	if !ok {
		return nil, 0, "", ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(b)), int64(len(b)), "", nil
}
func (s *memStore) Delete(_ context.Context, key string) error { delete(s.m, key); return nil }
func (s *memStore) Ping(context.Context) error                 { return nil }

func TestStorageHelpersMem(t *testing.T) {
	ctx := context.Background()
	mem := &memStore{m: map[string][]byte{}}
	s := New(mem, "t")
	key, err := s.PutBytes(ctx, AreaQASources, "7", "f.xlsx", "x", []byte("data"))
	if err != nil || !strings.HasPrefix(key, "t/qa-sources/7/") {
		t.Fatalf("PutBytes: %q %v", key, err)
	}
	got, err := s.ReadAll(ctx, key)
	if err != nil || string(got) != "data" {
		t.Fatalf("ReadAll: %q %v", got, err)
	}
	s.DeleteQuiet(key, "")
	if _, _, err := s.Open(ctx, key); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Open отсутствующего объекта: %v", err)
	}
}

func TestStorageParsePathStyle(t *testing.T) {
	tests := []struct {
		raw, endpoint string
		want          bool
	}{
		{"", "", false}, {"", "https://s3.example.com/", true}, {"true", "", true}, {"false", "https://s3.example.com", false},
		{"0", "https://x", false}, {"bogus", "https://x", true}, {"bogus", "", false},
	}
	for _, tt := range tests {
		if got := ParsePathStyle(tt.raw, tt.endpoint); got != tt.want {
			t.Errorf("ParsePathStyle(%q,%q) = %v, want %v", tt.raw, tt.endpoint, got, tt.want)
		}
	}
}
