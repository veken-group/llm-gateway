package logcas

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func local(t *testing.T) (*Codec, *LocalFSStore) {
	s, e := NewLocalFSStore(t.TempDir())
	must(t, e)
	return NewCodec(Config{ImageMinBytes: 4, LRUSize: 32}, s), s
}

type counter struct {
	BlobStore
	reads int
}

func (s *counter) Get(ctx context.Context, h string) ([]byte, error) {
	s.reads++
	return s.BlobStore.Get(ctx, h)
}

func TestMessages(t *testing.T) {
	c, s := local(t)
	ctx := t.Context()
	count := &counter{BlobStore: s}
	c.store = count
	data := []byte(strings.Repeat("png", 300))
	encoded := base64.StdEncoding.EncodeToString(data)
	folded := encoded[:12] + "\r\n" + encoded[12:]
	msg := fmt.Sprintf(`{"content":[{"image_url":{"url":"data:image/png;base64,%s"}},{"source":{"data":%q,"media_type":"image/png","type":"base64"}}],"role":"user"}`, encoded, folded)
	original := "[" + msg + "," + msg + `,{"content":"yes","role":"assistant"},{"input":[{"image_url":"data:image/png;base64,` + encoded + `","type":"input_image"}],"n":9007199254740993}]`
	out, st, e := c.CompactArray(ctx, original)
	must(t, e)
	if !IsManifest(out) || st.BlobsWritten != 4 {
		t.Fatal(st, out)
	}
	var normalized []any
	must(t, json.Unmarshal([]byte(original), &normalized))
	canonical, _ := json.Marshal(normalized)
	if fp, ok := ExtractFingerprint(out); !ok || fp != digest(canonical) {
		t.Fatal(fp)
	}
	got, e := c.Hydrate(ctx, out)
	must(t, e)
	if got != original || count.reads != 4 {
		t.Fatal(count.reads, got)
	}
	if v, st, e := c.CompactArray(ctx, out); v != out || e != nil || st.BlobsWritten != 0 {
		t.Fatal(v, e)
	}
	p := s.path(digest(data))
	b, e := os.ReadFile(p)
	must(t, e)
	if b[0] != 0 || string(b[1:]) != string(data) {
		t.Fatal("not raw")
	}
	must(t, os.Remove(p))
	got, e = c.Hydrate(ctx, out)
	must(t, e)
	if strings.Count(got, "expired blob:") != 5 {
		t.Fatal(got)
	}
	m, _ := parseManifest(out)
	must(t, os.Remove(s.path(m.Refs[0])))
	got, e = c.Hydrate(ctx, out)
	must(t, e)
	if strings.Count(got, "expired log blob") != 2 {
		t.Fatal(got)
	}
}

func TestGrowingHistory(t *testing.T) {
	c, _ := local(t)
	var a []string
	var written, total, stored int64
	for i := range 20 {
		a = append(a, fmt.Sprintf("turn %d %s", i, strings.Repeat("text", 2048)))
		b, _ := json.Marshal(a)
		out, st, e := c.CompactArray(t.Context(), string(b))
		must(t, e)
		written += st.BlobsWritten
		stored += st.BytesWritten + int64(len(out))
		total += int64(len(b))
	}
	t.Logf("210 references, %d writes, %d bytes -> %d including manifests before zstd", written, total, stored)
	if written != 20 || stored*9 >= total {
		t.Fatal(written, total, stored)
	}
}

func TestConcurrent(t *testing.T) {
	c, _ := local(t)
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			for j := range 40 {
				raw := fmt.Sprintf(`[{"k":%d},"shared",%d]`, i, j%5)
				out, _, e := c.CompactArray(t.Context(), raw)
				if e != nil {
					t.Error(e)
					return
				}
				got, e := c.Hydrate(t.Context(), out)
				if e != nil || got != raw {
					t.Error(got, e)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestFS(t *testing.T) {
	c, s := local(t)
	ctx := t.Context()
	cut := time.Now().Add(-time.Hour)
	old := cut.Add(-time.Hour)
	for i := range 3 {
		b := []byte(strings.Repeat(fmt.Sprint(i), 4096))
		h := digest(b)
		w, e := s.PutIfAbsent(ctx, h, b, false)
		must(t, e)
		if !w {
			t.Fatal("missing write")
		}
		w, e = s.PutIfAbsent(ctx, h, b, false)
		must(t, e)
		if w {
			t.Fatal("duplicate")
		}
		framed, e := os.ReadFile(s.path(h))
		must(t, e)
		if framed[0] != 1 {
			t.Fatal("not compressed")
		}
		if i < 2 {
			must(t, os.Chtimes(s.path(h), old, old))
		}
		if i == 1 {
			must(t, s.Touch(ctx, h))
		}
	}
	tmp := filepath.Join(s.root, ".tmp1")
	must(t, os.WriteFile(tmp, nil, 0600))
	must(t, os.Chtimes(tmp, old, old))
	n, size, e := c.SweepExpired(ctx, cut)
	must(t, e)
	if n != 1 || size <= 0 {
		t.Fatal(n, size)
	}
	_, e = os.Stat(tmp)
	must(t, e)
	h := digest([]byte(strings.Repeat("0", 4096)))
	if !errors.Is(s.Touch(ctx, h), ErrNotFound) {
		t.Fatal("missing touch")
	}
	c.cache.add(h, 0)
	_, w, e := c.Put(ctx, []byte(strings.Repeat("0", 4096)), false)
	must(t, e)
	if !w {
		t.Fatal("missing rewrite")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, _, e = c.SweepExpired(canceled, cut)
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e = s.Get(ctx, strings.Repeat("../", 22)); e == nil {
		t.Fatal("invalid key")
	}
}

func TestBlob(t *testing.T) {
	c, s := local(t)
	for _, raw := range []string{"plain text", `{"client":"cas+b64://v1/x"}`, ` [ 2, 1 ] `} {
		out, _, e := c.CompactBlob(t.Context(), raw, 1)
		must(t, e)
		got, e := c.Hydrate(t.Context(), out)
		must(t, e)
		if got != raw {
			t.Fatal(got)
		}
		must(t, os.Remove(s.path(digest([]byte(raw)))))
		got, e = c.Hydrate(t.Context(), out)
		must(t, e)
		if !strings.HasPrefix(got, "[expired blob:") {
			t.Fatal(got)
		}
	}
	if TruncateRunes("一🚀二", 2) != "一🚀" {
		t.Fatal("runes")
	}
}

func TestConfig(t *testing.T) {
	set := func(k, v string) { t.Setenv("LLM_GATEWAY_CAS_"+k, v) }
	for _, k := range strings.Fields("BACKEND DIR LRU_SIZE TOUCH_INTERVAL_HOURS INLINE_THRESHOLD_BYTES IMAGE_MIN_BYTES S3_ENDPOINT S3_BUCKET S3_REGION S3_PREFIX S3_ACCESS_KEY S3_SECRET_KEY S3_PATH_STYLE") {
		set(k, "")
	}
	c, e := ConfigFromEnv()
	must(t, e)
	if c.Enabled() || c.LRUSize != 262144 || c.TouchIntervalHours != 12 || c.InlineThresholdBytes != 4096 || c.ImageMinBytes != 8192 || !c.S3PathStyle || c.S3Prefix != "log-blobs" || c.S3Region != "us-east-1" {
		t.Fatal(c)
	}
	codec, e := NewFromConfig(c)
	must(t, e)
	if codec != nil {
		t.Fatal("enabled")
	}
	for _, bad := range []string{"fs", "s3", "unknown"} {
		set("BACKEND", bad)
		if _, e := ConfigFromEnv(); e == nil {
			t.Fatal(bad)
		}
	}
	set("BACKEND", "")
	set("DIR", t.TempDir())
	set("LRU_SIZE", "64")
	c, e = ConfigFromEnv()
	must(t, e)
	if !c.Enabled() || c.Backend != "fs" || c.LRUSize != 64 {
		t.Fatal(c)
	}
	for _, k := range strings.Fields("LRU_SIZE TOUCH_INTERVAL_HOURS INLINE_THRESHOLD_BYTES IMAGE_MIN_BYTES S3_PATH_STYLE") {
		set(k, "-2")
		if _, e := ConfigFromEnv(); e == nil {
			t.Fatal(k)
		}
		set(k, "")
	}
	set("BACKEND", "off")
	c, e = ConfigFromEnv()
	must(t, e)
	if c.Enabled() {
		t.Fatal(c)
	}
}
