// Package argon2 is the password hasher adapter (argon2id, PHC string format).
package argon2

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	passes  = 2
	memory  = 64 * 1024 // KiB
	threads = 2
	keyLen  = 32
	saltLen = 16
)

// Hasher implements identity's domain.Hasher. Parallel hashing is bounded
// because each hash uses 64 MiB.
type Hasher struct{}

var sem = make(chan struct{}, 4)

func (Hasher) Hash(pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sem <- struct{}{}
	key := argon2.IDKey([]byte(pw), salt, passes, memory, threads, keyLen)
	<-sem
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, passes, threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func (Hasher) Verify(pw, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var ver int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &ver); err != nil || ver != argon2.Version {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	if m > 256*1024 || t > 10 || p == 0 || p > 16 { // guard against DoS from a corrupt hash
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	sem <- struct{}{}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	<-sem
	return subtle.ConstantTimeCompare(got, want) == 1
}
