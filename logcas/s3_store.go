package logcas

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type S3Store struct {
	framing
	cfg    Config
	base   url.URL
	prefix string
	client http.Client
}

func NewS3Store(c Config) (*S3Store, error) {
	c.Backend = "s3"
	if e := c.validate(); e != nil {
		return nil, e
	}
	if c.S3Region == "" {
		c.S3Region = "us-east-1"
	}
	u, _ := url.Parse(c.S3Endpoint)
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.RawPath = ""
	if c.S3PathStyle {
		u.Path += "/" + c.S3Bucket
	} else {
		u.Host = c.S3Bucket + "." + u.Host
	}
	prefix := strings.Trim(c.S3Prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	return &S3Store{newFraming(), c, *u, prefix, http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (s *S3Store) Close() error { s.client.CloseIdleConnections(); return s.close() }
func mac(k []byte, msg string) []byte {
	m := hmac.New(sha256.New, k)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

func escape(path string) string {
	return strings.ReplaceAll(strings.ReplaceAll(url.QueryEscape(path), "+", "%20"), "%2F", "/")
}

func (s *S3Store) sign(r *http.Request, body []byte, now time.Time) {
	stamp := now.UTC().Format("20060102T150405Z")
	day := stamp[:8]
	hash := digest(body)
	r.Header.Set("X-Amz-Date", stamp)
	r.Header.Set("X-Amz-Content-Sha256", hash)
	names := []string{"host"}
	for name := range r.Header {
		names = append(names, strings.ToLower(name))
	}
	sort.Strings(names)
	var headers strings.Builder
	for _, name := range names {
		v := r.Header.Get(name)
		if name == "host" {
			v = r.URL.Host
		}
		fmt.Fprintf(&headers, "%s:%s\n", name, v)
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, headers.String(), signed, hash}, "\n")
	scope := day + "/" + s.cfg.S3Region + "/s3/aws4_request"
	msg := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + digest([]byte(canonical))
	k := mac([]byte("AWS4"+s.cfg.S3SecretKey), day)
	k = mac(mac(mac(k, s.cfg.S3Region), "s3"), "aws4_request")
	r.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.cfg.S3AccessKey+"/"+scope+", SignedHeaders="+signed+", Signature="+hex.EncodeToString(mac(k, msg)))
}

func (s *S3Store) request(ctx context.Context, method, k string, q url.Values, b []byte, h http.Header) ([]byte, error) {
	u := s.base
	u.Path += "/" + k
	u.RawPath = escape(u.Path)
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	r, e := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	if h != nil {
		r.Header = h
	}
	s.sign(r, b, time.Now())
	resp, e := s.client.Do(r)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, ErrNotFound
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("CAS S3 %s: %s", method, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func (s *S3Store) PutIfAbsent(ctx context.Context, h string, b []byte, raw bool) (bool, error) {
	if !valid(h) || digest(b) != h {
		return false, errInvalid
	}
	k := s.prefix + key(h)
	_, e := s.request(ctx, "HEAD", k, nil, nil, nil)
	if !errors.Is(e, ErrNotFound) {
		return false, e
	}
	_, e = s.request(ctx, "PUT", k, nil, s.frame(b, raw), nil)
	return e == nil, e
}

func (s *S3Store) Get(ctx context.Context, h string) ([]byte, error) {
	if !valid(h) {
		return nil, errInvalid
	}
	b, e := s.request(ctx, "GET", s.prefix+key(h), nil, nil, nil)
	if e != nil {
		return nil, e
	}
	return s.decode(h, b)
}

func (s *S3Store) Touch(ctx context.Context, h string) error {
	if !valid(h) {
		return errInvalid
	}
	k := s.prefix + key(h)
	b, e := s.request(ctx, "PUT", k, nil, nil, http.Header{"X-Amz-Copy-Source": {escape("/" + s.cfg.S3Bucket + "/" + k)}, "X-Amz-Metadata-Directive": {"REPLACE"}})
	if e != nil || len(b) == 0 {
		return e
	}
	// CopyObject can carry an embedded error even on HTTP 200.
	var result struct {
		XMLName xml.Name `xml:"CopyObjectResult"`
	}
	return xml.Unmarshal(b, &result)
}

func (s *S3Store) SweepExpired(ctx context.Context, cutoff time.Time) (n, size int64, err error) {
	q := url.Values{"list-type": {"2"}, "prefix": {s.prefix}}
	for {
		b, e := s.request(ctx, "GET", "", q, nil, nil)
		if e != nil {
			return n, size, e
		}
		var page struct {
			IsTruncated           bool
			NextContinuationToken string
			Contents              []struct {
				Key          string
				LastModified time.Time
				Size         int64
				ETag         string
			}
		}
		if e = xml.Unmarshal(b, &page); e != nil {
			return n, size, e
		}
		for _, o := range page.Contents {
			if !strings.HasPrefix(o.Key, s.prefix) || !blobKey(strings.TrimPrefix(o.Key, s.prefix)) || o.LastModified.IsZero() || !o.LastModified.Before(cutoff) {
				continue
			}
			if _, e = s.request(ctx, "DELETE", o.Key, nil, nil, nil); errors.Is(e, ErrNotFound) {
				continue
			}
			if e != nil {
				return n, size, e
			}
			n++
			size += o.Size
		}
		if !page.IsTruncated {
			return n, size, nil
		}
		if page.NextContinuationToken == "" || page.NextContinuationToken == q.Get("continuation-token") {
			return n, size, errInvalid
		}
		q.Set("continuation-token", page.NextContinuationToken)
	}
}
