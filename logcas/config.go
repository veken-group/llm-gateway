package logcas

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Backend, Dir                                                       string
	LRUSize, TouchIntervalHours, InlineThresholdBytes, ImageMinBytes   int
	S3Endpoint, S3Bucket, S3Region, S3Prefix, S3AccessKey, S3SecretKey string
	S3PathStyle                                                        bool
}

func (c Config) Enabled() bool {
	return c.Backend == "fs" || c.Backend == "s3" || c.Backend == "" && c.Dir != ""
}

func ConfigFromEnv() (Config, error) {
	env := func(k string) string { return os.Getenv("LLM_GATEWAY_CAS_" + k) }
	c := Config{
		Backend:              env("BACKEND"),
		Dir:                  env("DIR"),
		LRUSize:              262144,
		TouchIntervalHours:   12,
		InlineThresholdBytes: 4096,
		ImageMinBytes:        8192,
		S3Endpoint:           env("S3_ENDPOINT"),
		S3Bucket:             env("S3_BUCKET"),
		S3Region:             env("S3_REGION"),
		S3Prefix:             env("S3_PREFIX"),
		S3AccessKey:          env("S3_ACCESS_KEY"),
		S3SecretKey:          env("S3_SECRET_KEY"),
		S3PathStyle:          true,
	}
	if c.Backend == "" && c.Dir != "" {
		c.Backend = "fs"
	}
	if c.S3Region == "" {
		c.S3Region = "us-east-1"
	}
	if c.S3Prefix == "" {
		c.S3Prefix = "log-blobs"
	}
	for k, p := range map[string]*int{
		"LRU_SIZE":               &c.LRUSize,
		"TOUCH_INTERVAL_HOURS":   &c.TouchIntervalHours,
		"INLINE_THRESHOLD_BYTES": &c.InlineThresholdBytes,
		"IMAGE_MIN_BYTES":        &c.ImageMinBytes,
	} {
		if s := env(k); s != "" {
			n, e := strconv.Atoi(s)
			if e != nil || n <= 0 {
				return c, fmt.Errorf("invalid LLM_GATEWAY_CAS_%s", k)
			}
			*p = n
		}
	}
	if s := env("S3_PATH_STYLE"); s != "" {
		v, e := strconv.ParseBool(s)
		if e != nil {
			return c, fmt.Errorf("invalid LLM_GATEWAY_CAS_S3_PATH_STYLE")
		}
		c.S3PathStyle = v
	}
	return c, c.validate()
}

func (c Config) validate() error {
	if c.TouchIntervalHours > int((1<<63-1)/time.Hour) {
		return fmt.Errorf("CAS touch interval too large")
	}
	switch c.Backend {
	case "", "off", "disabled":
	case "fs":
		if c.Dir == "" {
			return fmt.Errorf("CAS directory required")
		}
	case "s3":
		u, e := url.Parse(c.S3Endpoint)
		if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(c.S3Bucket) == "" || strings.ContainsAny(c.S3Bucket, "/ :") || c.S3AccessKey == "" || c.S3SecretKey == "" {
			return fmt.Errorf("invalid CAS S3 endpoint, bucket or credentials")
		}
	default:
		return fmt.Errorf("invalid CAS backend")
	}
	return nil
}
