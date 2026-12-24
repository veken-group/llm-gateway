package logcas

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

func walk(v any, raw bool, f func(string, bool) (string, error)) (any, error) {
	var e error
	switch x := v.(type) {
	case string:
		return f(x, raw)
	case []any:
		for i, val := range x {
			x[i], e = walk(val, false, f)
			if e != nil {
				return nil, e
			}
		}
	case map[string]any:
		binary := x["type"] == "base64"
		for k, val := range x {
			x[k], e = walk(val, binary && k == "data", f)
			if e != nil {
				return nil, e
			}
		}
	}
	return v, nil
}

const dataPrefix = "cas+b64://v1/"
const rawPrefix = "cas+b64raw://v1/"
const literal = "cas+literal:"

var mimePattern = regexp.MustCompile("^[a-zA-Z0-9/+.-]+$")

func (c *Codec) extract(ctx context.Context, x string, raw bool, st *CompactStats) (string, error) {
	if strings.HasPrefix(x, dataPrefix) || strings.HasPrefix(x, rawPrefix) || strings.HasPrefix(x, literal) {
		return literal + x, nil
	}
	if len(x) < c.cfg.ImageMinBytes {
		return x, nil
	}
	prefix, payload, query := rawPrefix, x, "?"
	if strings.HasPrefix(x, "data:") {
		mime, s, ok := strings.Cut(x[5:], ";base64,")
		if !ok || !mimePattern.MatchString(mime) {
			return x, nil
		}
		prefix, payload, query = dataPrefix, s, "?mime="+url.QueryEscape(mime)+"&"
	} else if !raw {
		return x, nil
	}
	b, e := base64.StdEncoding.Strict().DecodeString(payload)
	if e != nil || len(b) == 0 {
		return x, nil
	}
	h, e := c.save(ctx, b, true, st)
	if e != nil {
		return "", e
	}
	marker := prefix + h + query + "bytes=" + strconv.Itoa(len(b))
	// Preserve the exact positions and kinds of MIME line breaks.
	if strings.ContainsAny(payload, "\r\n") {
		var breaks []string
		for i, r := range payload {
			if r == '\r' || r == '\n' {
				breaks = append(breaks, strconv.Itoa(i)+string(r))
			}
		}
		marker += "&breaks=" + url.QueryEscape(strings.Join(breaks, ","))
	}
	return marker, nil
}

func expired(h string, n int) string { return fmt.Sprintf("[expired blob: %.12s, %d bytes]", h, n) }
func restore(x string, fetch func(string) ([]byte, error)) (string, error) {
	if strings.HasPrefix(x, literal) {
		return x[len(literal):], nil
	}
	if !strings.HasPrefix(x, dataPrefix) && !strings.HasPrefix(x, rawPrefix) {
		return x, nil
	}
	u, e := url.Parse(x)
	if e != nil {
		return x, nil
	}
	h := strings.TrimPrefix(u.Path, "/")
	q := u.Query()
	n, e := strconv.Atoi(q.Get("bytes"))
	if !valid(h) || e != nil {
		return x, nil
	}
	b, e := fetch(h)
	if errors.Is(e, ErrNotFound) {
		return expired(h, n), nil
	}
	if e != nil {
		return "", e
	}
	payload := base64.StdEncoding.EncodeToString(b)
	if breaks := q.Get("breaks"); breaks != "" {
		var out strings.Builder
		for _, part := range strings.Split(breaks, ",") {
			if len(part) < 2 {
				return "", errInvalid
			}
			pos, e := strconv.Atoi(part[:len(part)-1])
			if e != nil || pos < out.Len() || pos-out.Len() > len(payload) {
				return "", errInvalid
			}
			i := pos - out.Len()
			out.WriteString(payload[:i])
			out.WriteByte(part[len(part)-1])
			payload = payload[i:]
		}
		payload = out.String() + payload
	}
	if u.Scheme == "cas+b64" {
		payload = "data:" + q.Get("mime") + ";base64," + payload
	}
	return payload, nil
}
