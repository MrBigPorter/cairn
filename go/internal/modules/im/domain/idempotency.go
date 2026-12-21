package im

// Idempotency key bounds.
const (
	MinIdempotencyKeyLength = 1
	MaxIdempotencyKeyLength = 128
)

// ValidIdempotencyKey reports whether key is 1-128 visible ASCII characters.
func ValidIdempotencyKey(key string) bool {
	if len(key) < MinIdempotencyKeyLength || len(key) > MaxIdempotencyKeyLength {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}
	return true
}
