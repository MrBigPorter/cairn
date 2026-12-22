package im

import (
	"crypto/sha256"
	"encoding/binary"
	"hash"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// sendRequestHashVersion is the domain-separated version prefix for the
// normalized send request hash. Bump it only when the encoding changes.
const sendRequestHashVersion byte = 1

// hashSendRequest returns the SHA-256 of the length-prefixed normalized send
// request fields. Scope columns (app, principal, operation, idempotency key)
// and generated values (message ID, timestamps) are intentionally excluded.
func hashSendRequest(
	conversationID string,
	messageType imdomain.MessageType,
	content string,
	canonicalMeta []byte,
) []byte {
	digest := sha256.New()
	digest.Write([]byte{sendRequestHashVersion})
	writeLengthPrefixed(digest, []byte(conversationID))
	writeLengthPrefixed(digest, []byte(messageType))
	writeLengthPrefixed(digest, []byte(content))
	writeLengthPrefixed(digest, canonicalMeta)
	return digest.Sum(nil)
}

// hashIdempotencyKey returns the SHA-256 of the raw Idempotency-Key bytes. It
// deliberately adds no version or length prefix so the hash depends only on
// the key value.
func hashIdempotencyKey(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}

// writeLengthPrefixed writes a 4-byte big-endian length followed by value so
// adjacent fields cannot collide through concatenation.
func writeLengthPrefixed(digest hash.Hash, value []byte) {
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(value)))
	digest.Write(length[:])
	digest.Write(value)
}
