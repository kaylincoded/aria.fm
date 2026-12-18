package report

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math/bits"
	"strconv"
)

// maxDifficulty bounds the work the app will try. The service asks for 20
// bits (about a million hashes); anything past this is a broken or hostile
// answer, and Solve refuses it rather than spin.
const maxDifficulty = 60

// Solve finds the first nonce, counting up in base 36 from 0, for which
// SHA-256(challenge ":" nonce) starts with difficulty zero bits. It is the
// service's own solver (aria.fm-report, src/challenge.ts) in Go, so both
// agree on the first answer. It stops when ctx is done.
func Solve(ctx context.Context, challenge string, difficulty int) (string, error) {
	if difficulty < 0 || difficulty > maxDifficulty {
		return "", fmt.Errorf("report: refusing proof-of-work difficulty %d", difficulty)
	}
	buf := make([]byte, 0, len(challenge)+16)
	buf = append(buf, challenge...)
	buf = append(buf, ':')
	prefix := len(buf)
	for i := int64(0); ; i++ {
		if i&0xfff == 0 {
			if err := ctx.Err(); err != nil {
				return "", err
			}
		}
		buf = strconv.AppendInt(buf[:prefix], i, 36)
		sum := sha256.Sum256(buf)
		if zeroBits(sum[:]) >= difficulty {
			return string(buf[prefix:]), nil
		}
	}
}

// zeroBits counts the leading zero bits of b.
func zeroBits(b []byte) int {
	n := 0
	for _, x := range b {
		if x != 0 {
			return n + bits.LeadingZeros8(x)
		}
		n += 8
	}
	return n
}
