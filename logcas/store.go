package logcas

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/klauspost/compress/zstd"
	"time"
)

var ErrNotFound = errors.New("CAS blob not found")
var errInvalid = errors.New("invalid CAS object")

type BlobStore interface {
	PutIfAbsent(context.Context, string, []byte, bool) (bool, error)
	Get(context.Context, string) ([]byte, error)
	Touch(context.Context, string) error
	SweepExpired(context.Context, time.Time) (int64, int64, error)
	Close() error
}

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func valid(h string) bool {
	if len(h) != 64 {
		return false
	}
	for _, r := range h {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

func key(h string) string   { return h[:2] + "/" + h[2:4] + "/" + h + ".blob" }
func blobKey(k string) bool { return len(k) == 75 && valid(k[6:70]) && key(k[6:70]) == k }

// EncodeAll and DecodeAll support concurrent independent frames.
type framing struct {
	encoder *zstd.Encoder
	decoder *zstd.Decoder
}

func newFraming() framing {
	var encoder, _ = zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault))
	var decoder, _ = zstd.NewReader(nil)
	return framing{encoder, decoder}
}

func (f framing) close() error { f.decoder.Close(); return f.encoder.Close() }

func (f framing) frame(b []byte, raw bool) []byte {
	if !raw {
		if z := f.encoder.EncodeAll(b, []byte{1}); len(z)-1 < len(b) {
			return z
		}
	}
	return append([]byte{0}, b...)
}

func (f framing) decode(h string, b []byte) ([]byte, error) {
	if len(b) == 0 {
		return nil, errInvalid
	}
	tag, b := b[0], b[1:]
	switch tag {
	case 0:
	case 1:
		var e error
		b, e = f.decoder.DecodeAll(b, nil)
		if e != nil {
			return nil, e
		}
	default:
		return nil, errInvalid
	}
	if digest(b) != h {
		return nil, errInvalid
	}
	return b, nil
}
