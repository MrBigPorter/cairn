package database

import (
	"bytes"
	"strings"
	"testing"
)

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestJSONB_ScanHandlesSupportedSourcesAndCopiesBytes(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		value := JSONB([]byte("seed"))
		if err := value.Scan(nil); err != nil {
			t.Fatalf("Scan(nil) error = %v", err)
		}
		if value != nil {
			t.Fatalf("Scan(nil) = %q, want nil", value)
		}
	})

	t.Run("bytes are copied", func(t *testing.T) {
		src := []byte(`{"width":640,"height":480}`)
		var value JSONB
		if err := value.Scan(src); err != nil {
			t.Fatalf("Scan([]byte) error = %v", err)
		}
		if !bytes.Equal(value, src) {
			t.Fatalf("Scan([]byte) = %s, want %s", value, src)
		}
		src[0] = '['
		if !bytes.Equal(value, []byte(`{"width":640,"height":480}`)) {
			t.Fatalf("Scan([]byte) aliased source buffer: %s", value)
		}
	})

	t.Run("string", func(t *testing.T) {
		var value JSONB
		if err := value.Scan(`{"file_name":"notes.txt","size_bytes":12}`); err != nil {
			t.Fatalf("Scan(string) error = %v", err)
		}
		if string(value) != `{"file_name":"notes.txt","size_bytes":12}` {
			t.Fatalf("Scan(string) = %s", value)
		}
	})
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestJSONB_ScanRejectsUnsupportedTypeWithoutLeakingValue(t *testing.T) {
	var value JSONB
	err := value.Scan(42)
	if err == nil {
		t.Fatal("Scan(int) error = nil, want error")
	}
	if !strings.Contains(err.Error(), "JSONB") {
		t.Fatalf("Scan(int) error = %v, want JSONB context", err)
	}
	if strings.Contains(err.Error(), "42") {
		t.Fatalf("Scan(int) error leaked source value: %v", err)
	}
}
