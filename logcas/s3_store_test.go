package logcas

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestS3(t *testing.T) {
	ctx := t.Context()
	raw := []byte(strings.Repeat("sample", 500))
	h := digest(raw)
	path := "/bucket/log blobs/" + key(h)
	var mu sync.Mutex
	var object []byte
	var copies, puts, pages int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		b, e := io.ReadAll(r.Body)
		if e != nil {
			t.Error(e)
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=access/") || r.Header.Get("X-Amz-Content-Sha256") != digest(b) {
			t.Error("unsigned request")
		}
		if r.URL.Query().Get("list-type") == "2" {
			pages++
			if r.URL.Query().Get("prefix") != "log blobs/" {
				t.Error(r.URL)
			}
			if pages == 1 {
				fmt.Fprintf(w, `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>a+b</NextContinuationToken><Contents><Key>log blobs/%s</Key><LastModified>2099-01-01T00:00:00Z</LastModified></Contents></ListBucketResult>`, key(digest(nil)))
				return
			}
			if r.URL.Query().Get("continuation-token") != "a+b" {
				t.Error("bad token")
			}
			fmt.Fprintf(w, `<ListBucketResult><Contents><Key>log blobs/%s</Key><Size>%d</Size><LastModified>2001-01-01T00:00:00Z</LastModified></Contents></ListBucketResult>`, key(h), len(object))
			return
		}
		if r.URL.Path != path {
			t.Error(r.URL)
		}
		if object == nil && r.Method != "PUT" {
			w.WriteHeader(404)
			return
		}
		switch r.Method {
		case "HEAD":
		case "PUT":
			if src := r.Header.Get("X-Amz-Copy-Source"); src != "" {
				if src != strings.ReplaceAll(path, " ", "%20") || r.Header.Get("X-Amz-Metadata-Directive") != "REPLACE" {
					t.Error("invalid copy")
				}
				copies++
				fmt.Fprint(w, "<CopyObjectResult/>")
			} else {
				puts++
				object = b
			}
		case "GET":
			w.Write(object)
		case "DELETE":
			object = nil
			w.WriteHeader(204)
		default:
			t.Error(r.Method)
		}
	}))
	defer server.Close()
	cfg := Config{S3Endpoint: server.URL, S3Bucket: "bucket", S3Prefix: "log blobs", S3PathStyle: true, S3AccessKey: "access", S3SecretKey: "secret"}
	s, e := NewS3Store(cfg)
	must(t, e)
	defer s.Close()
	r, _ := http.NewRequest("GET", "https://example.test/bucket/a%20b", nil)
	s.sign(r, nil, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	if !strings.HasSuffix(r.Header.Get("Authorization"), "Signature=eb32f49ce3a9575f04390fc989a42f3fe8e58d5df2c663e3b9cfbae1a1490d43") {
		t.Fatal(r.Header)
	}
	for _, want := range []bool{true, false} {
		w, e := s.PutIfAbsent(ctx, h, raw, false)
		must(t, e)
		if w != want {
			t.Fatal(w)
		}
	}
	must(t, s.Touch(ctx, h))
	got, e := s.Get(ctx, h)
	must(t, e)
	if string(got) != string(raw) {
		t.Fatal("roundtrip")
	}
	n, size, e := s.SweepExpired(ctx, time.Now())
	must(t, e)
	if n != 1 || size <= 0 {
		t.Fatal(n, size)
	}
	if _, e = s.Get(ctx, h); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
	mu.Lock()
	defer mu.Unlock()
	if copies != 1 || puts != 1 || pages != 2 {
		t.Fatal(copies, puts, pages)
	}
	cfg.S3PathStyle = false
	cfg.S3Endpoint = "https://example.test"
	v, e := NewS3Store(cfg)
	must(t, e)
	if v.base.Host != "bucket.example.test" {
		t.Fatal(v.base)
	}
}
