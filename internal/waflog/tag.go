package waflog

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// Rotate at process restart. Never persist keys or unscoped tags.
var tagKey = func() (key [32]byte) { rand.Read(key[:]); return }()

func HiddenTag(key string) string {
	if key == "" || len(key) > 512 {
		return ""
	}
	return digest("field", key)
}
func scopeTag(service int64, t Target) string {
	return digest(strconv.FormatInt(service, 10)+":"+t.Variable, t.Tag)
}
func digest(scope, key string) string {
	h := hmac.New(sha256.New, tagKey[:])
	h.Write([]byte(scope + "\x00" + key))
	return hex.EncodeToString(h.Sum(nil)[:12])
}
