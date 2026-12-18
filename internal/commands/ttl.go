package commands

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ajromen/LSM-KV-Engine/internal/core"
	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

func init() {
	register(Command{Name: "ttl", Run: ttl, Web: true})
	register(Command{Name: "expire", Run: expire, Web: true})
}

func ParseTTL(s string) (int64, error) {
	units := []struct {
		suffix string
		millis int64
	}{
		{"ms", 1},
		{"min", 60_000},
		{"h", 3_600_000},
		{"D", 86_400_000},
		{"M", 2_592_000_000},
		{"Y", 31_536_000_000},
		{"s", 1_000},
	}

	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			n, err := strconv.ParseInt(strings.TrimSuffix(s, u.suffix), 10, 64)
			if err != nil {
				return 0, fmt.Errorf("invalid TTL: %s", s)
			}
			return n * u.millis, nil
		}
	}

	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid TTL: %s", s)
	}
	return n * 1_000, nil
}

func ttl(e *core.Engine, p []string) Result {
	if len(p) != 2 {
		return Fail("Usage: ttl <key>")
	}

	key := p[1]
	value, found, err := e.GetTTL([]byte(key))
	if err != nil {
		return FailErr("TTL: ", err)
	}
	if !found || value == 0 {
		return Result{
			Text: "TTL: key '" + key + "' not found or doesnt have ttl",
			Kind: KindError,
			Err:  apperr.ErrNotFound,
		}
	}
	t := time.UnixMilli(value)
	if t.Before(time.Now()) {
		return Fail("TTL: key '%s' expired", key)
	}
	return OK("Key: '%s', TTL: %dms, Expires At: %s", key, t.UnixMilli()-time.Now().UnixMilli(), t.Format("15:04:05 02 Jan 2006 "))
}

func expire(e *core.Engine, p []string) Result {
	if len(p) < 3 {
		return Fail("Usage: expire <key1> <key2> ... <keyN> <ttl>")
	}

	ttlMs, err := ParseTTL(p[len(p)-1])
	if err != nil {
		return Fail("Invalid TTL format")
	}

	keys := p[1 : len(p)-1]
	for _, key := range keys {
		val, found, err := e.Get([]byte(key))
		if err != nil {
			return FailErr(fmt.Sprintf("error checking key '%s': ", key), err)
		}
		if !found {
			return Result{
				Text: fmt.Sprintf("key not found: %s", key),
				Kind: KindError,
				Err:  apperr.ErrNotFound,
			}
		}

		if err := e.PutWithTTL([]byte(key), val, ttlMs); err != nil {
			return FailErr(fmt.Sprintf("error setting TTL for '%s': ", key), err)
		}
	}

	return OK("Expire set for %d keys (%dms)", len(keys), ttlMs)
}
