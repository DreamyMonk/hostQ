// Package totp makes and checks the codes of two-step login (RFC 6238).
package totp

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const Step = 30

func Code(secret string, counter int64) string {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil || len(key) == 0 {
		return ""
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at:])&0x7fffffff)%1000000)
}

// Match returns the counter that a code belongs to, or 0. The clock of a
// phone may be one step off.
func Match(secret, code string, now time.Time) int64 {
	code = strings.Join(strings.Fields(code), "")
	for _, off := range []int64{0, -1, 1} {
		counter := now.Unix()/Step + off
		if want := Code(secret, counter); want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return counter
		}
	}
	return 0
}

func Link(username, host, key string) string {
	return "otpauth://totp/" + url.PathEscape("hostQ:"+username+"@"+host) + "?" + url.Values{"secret": {key}, "issuer": {"hostQ"}}.Encode()
}
