package logcas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Codec struct {
	store BlobStore
	cache cache
	cfg   Config
}
type CompactStats struct{ BlobsWritten, BytesWritten, RawBytes int64 }
type manifest struct {
	Version  int      `json:"_cas_v1"`
	Kind     string   `json:"kind"`
	Refs     []string `json:"refs,omitempty"`
	Ref      string   `json:"ref,omitempty"`
	RawBytes int      `json:"rawBytes"`
	FP       string   `json:"fp,omitempty"`
	Literal  bool     `json:"literal,omitempty"`
}

func NewFromConfig(cfg Config) (*Codec, error) {
	if e := cfg.validate(); e != nil {
		return nil, e
	}
	if !cfg.Enabled() {
		return nil, nil
	}
	var s BlobStore
	var e error
	if cfg.Backend == "s3" {
		s, e = NewS3Store(cfg)
	} else {
		s, e = NewLocalFSStore(cfg.Dir)
	}
	if e != nil {
		return nil, e
	}
	return NewCodec(cfg, s), nil
}

func NewCodec(cfg Config, s BlobStore) *Codec {
	if cfg.LRUSize <= 0 {
		cfg.LRUSize = 262144
	}
	if cfg.TouchIntervalHours <= 0 {
		cfg.TouchIntervalHours = 12
	}
	if cfg.ImageMinBytes <= 0 {
		cfg.ImageMinBytes = 8192
	}
	if cfg.InlineThresholdBytes <= 0 {
		cfg.InlineThresholdBytes = 4096
	}
	c := &Codec{store: s, cfg: cfg}
	c.cache.init(cfg.LRUSize)
	return c
}

func (c *Codec) InlineThresholdBytes() int { return c.cfg.InlineThresholdBytes }
func (c *Codec) Close() error {
	if c == nil {
		return nil
	}
	return c.store.Close()
}

func (c *Codec) SweepExpired(ctx context.Context, cutoff time.Time) (int64, int64, error) {
	return c.store.SweepExpired(ctx, cutoff)
}

func (c *Codec) Get(ctx context.Context, h string) ([]byte, error) { return c.store.Get(ctx, h) }
func (c *Codec) Put(ctx context.Context, b []byte, raw bool) (string, bool, error) {
	if e := ctx.Err(); e != nil {
		return "", false, e
	}
	h := digest(b)
	now := time.Now().Unix()
	last, hit := c.cache.lookup(h)
	if hit && now-last < int64(c.cfg.TouchIntervalHours)*3600 {
		return h, false, nil
	}
	var written bool
	var e error
	if hit {
		e = c.store.Touch(ctx, h)
	}
	if !hit || errors.Is(e, ErrNotFound) {
		written, e = c.store.PutIfAbsent(ctx, h, b, raw)
		// FS refreshes on duplicate put. S3 HEAD alone does not.
		if e == nil && !written {
			if _, ok := c.store.(*LocalFSStore); !ok {
				e = c.store.Touch(ctx, h)
				if errors.Is(e, ErrNotFound) {
					written, e = c.store.PutIfAbsent(ctx, h, b, raw)
				}
			}
		}
	}
	if e == nil {
		c.cache.add(h, now)
	}
	return h, written, e
}

func (c *Codec) save(ctx context.Context, b []byte, raw bool, stats *CompactStats) (string, error) {
	h, w, e := c.Put(ctx, b, raw)
	if w {
		stats.BlobsWritten++
		stats.BytesWritten += int64(len(b))
	}
	return h, e
}

func TruncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	for i := range s {
		if max == 0 {
			return s[:i]
		}
		max--
	}
	return s
}

func parseManifest(s string) (m manifest, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "{") || !strings.Contains(s, `"_cas_v1"`) || json.Unmarshal([]byte(s), &m) != nil || m.Version != 1 {
		return m, false
	}
	return m, (m.Kind == "array" && m.Refs != nil) || (m.Kind == "blob" && valid(m.Ref))
}

func IsManifest(s string) bool { _, ok := parseManifest(s); return ok }
func ExtractFingerprint(s string) (string, bool) {
	// The writer always emits fp last, independent of the number of refs.
	const end = `"fp":"`
	if strings.HasPrefix(s, `{"_cas_v1":1,"kind":"array","refs":["`) && len(s) >= 72 && strings.HasSuffix(s, `"}`) && s[len(s)-72:len(s)-66] == end {
		h := s[len(s)-66 : len(s)-2]
		return h, valid(h)
	}
	m, ok := parseManifest(s)
	return m.FP, ok && m.Kind == "array" && len(m.Refs) > 0 && valid(m.FP)
}

func encode(m manifest, stats CompactStats) (string, CompactStats, error) {
	b, e := json.Marshal(m)
	return string(b), stats, e
}

func (c *Codec) CompactArray(ctx context.Context, s string) (string, CompactStats, error) {
	var st CompactStats
	if c == nil || strings.TrimSpace(s) == "" || IsManifest(s) {
		return s, st, nil
	}
	var a []any
	if e := json.Unmarshal([]byte(s), &a); e != nil {
		return s, st, e
	}
	if len(a) == 0 {
		return s, st, nil
	}
	// Match history's float64 normalization for fp, but retain exact numbers in storage.
	original, e := json.Marshal(a)
	if e != nil {
		return s, st, e
	}
	m := manifest{Version: 1, Kind: "array", RawBytes: len(s), FP: digest(original)}
	st.RawBytes = int64(len(s))
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	if e = d.Decode(&a); e != nil {
		return s, st, e
	}
	for _, v := range a {
		v, e = walk(v, false, func(x string, raw bool) (string, error) { return c.extract(ctx, x, raw, &st) })
		if e != nil {
			return s, st, e
		}
		b, e := json.Marshal(v)
		if e != nil {
			return s, st, e
		}
		h, e := c.save(ctx, b, false, &st)
		if e != nil {
			return s, st, e
		}
		m.Refs = append(m.Refs, h)
	}
	return encode(m, st)
}

func (c *Codec) CompactBlob(ctx context.Context, s string, minBytes int) (string, CompactStats, error) {
	var st CompactStats
	if c == nil || s == "" || len(s) < minBytes || IsManifest(s) {
		return s, st, nil
	}
	st.RawBytes = int64(len(s))
	h, e := c.save(ctx, []byte(s), false, &st)
	if e != nil {
		return s, st, e
	}
	// A literal marker supplied by a client must never dereference another log.
	return encode(manifest{Version: 1, Kind: "blob", Ref: h, RawBytes: len(s), Literal: strings.Contains(s, "cas+b64")}, st)
}

func (c *Codec) Hydrate(ctx context.Context, s string) (string, error) {
	if c == nil {
		return s, nil
	}
	m, ok := parseManifest(s)
	if !ok {
		return s, nil
	}
	cache := map[string][]byte{}
	fetch := func(h string) ([]byte, error) {
		if b, ok := cache[h]; ok {
			if b == nil {
				return nil, ErrNotFound
			}
			return b, nil
		}
		b, e := c.Get(ctx, h)
		if e == nil || errors.Is(e, ErrNotFound) {
			cache[h] = b
		}
		return b, e
	}
	expand := func(b []byte) (any, error) {
		var v any
		d := json.NewDecoder(strings.NewReader(string(b)))
		d.UseNumber()
		if e := d.Decode(&v); e != nil {
			return nil, e
		}
		return walk(v, false, func(x string, _ bool) (string, error) { return restore(x, fetch) })
	}
	if m.Kind == "blob" {
		b, e := fetch(m.Ref)
		if errors.Is(e, ErrNotFound) {
			return expired(m.Ref, m.RawBytes), nil
		}
		if e != nil {
			return "", e
		}
		if !m.Literal && strings.Contains(string(b), "cas+b64") && json.Valid(b) {
			v, e := expand(b)
			if e != nil {
				return "", e
			}
			b, e = json.Marshal(v)
			return string(b), e
		}
		return string(b), nil
	}
	a := make([]any, len(m.Refs))
	for i, h := range m.Refs {
		if !valid(h) {
			return "", errInvalid
		}
		b, e := fetch(h)
		if errors.Is(e, ErrNotFound) {
			a[i] = map[string]string{"role": "system", "content": fmt.Sprintf("[expired log blob %.12s]", h)}
			continue
		}
		if e != nil {
			return "", e
		}
		a[i], e = expand(b)
		if e != nil {
			return "", e
		}
	}
	b, e := json.Marshal(a)
	return string(b), e
}
