package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func withoutConfigClock(config map[string]interface{}) map[string]interface{} {
	copy := maps.Clone(config)
	delete(copy, "server_time")
	return copy
}

func matchesUserETag(header http.Header, etag string) bool {
	for _, field := range header.Values("If-None-Match") {
		for _, value := range strings.Split(field, ",") {
			value = strings.TrimSpace(value)
			if value == "*" || strings.TrimPrefix(value, "W/") == strings.TrimPrefix(etag, "W/") {
				return true
			}
		}
	}
	return false
}

func acceptsUserGzip(header http.Header) bool {
	wildcard := false
	for _, field := range header.Values("Accept-Encoding") {
		for value := range strings.SplitSeq(field, ",") {
			encoding, parameters, _ := strings.Cut(value, ";")
			encoding = strings.ToLower(strings.TrimSpace(encoding))
			if encoding != "gzip" && encoding != "*" {
				continue
			}
			quality := 1.0
			if name, raw, ok := strings.Cut(strings.TrimSpace(parameters), "="); ok && strings.EqualFold(strings.TrimSpace(name), "q") {
				quality, _ = strconv.ParseFloat(strings.TrimSpace(raw), 64)
			}
			accepted := quality > 0 && quality <= 1
			if encoding == "gzip" {
				return accepted
			}
			wildcard = accepted
		}
	}
	return wildcard
}

func serveCachedUserIndex(c *gin.Context, body []byte) {
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		serveIndex(c, body)
		return
	}
	etag := fmt.Sprintf(`W/"%x"`, sha256.Sum256(body))
	c.Header("Cache-Control", indexCacheControl)
	// Preserve the validator through the edge while keeping mandatory revalidation.
	c.Writer.Header().Add("Cache-Control", "no-transform")
	c.Writer.Header().Add("Vary", "Accept-Encoding")
	c.Header("ETag", etag)
	c.Writer.Header().Add("Server-Timing", fmt.Sprintf(`djclock;desc="%d"`, time.Now().UnixMilli()))
	if matchesUserETag(c.Request.Header, etag) {
		c.Status(http.StatusNotModified)
		return
	}
	if acceptsUserGzip(c.Request.Header) {
		var compressed bytes.Buffer
		writer := gzip.NewWriter(&compressed)
		_, _ = writer.Write(body)
		_ = writer.Close()
		body = compressed.Bytes()
		c.Header("Content-Encoding", "gzip")
	}
	if c.Request.Method == http.MethodHead {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Header("Content-Length", fmt.Sprint(len(body)))
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", body)
}
