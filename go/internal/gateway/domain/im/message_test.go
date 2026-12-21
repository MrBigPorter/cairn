package im

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

func testPtr[T any](value T) *T {
	return &value
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestMessageType_ValidAndSystem(t *testing.T) {
	cases := []struct {
		name        string
		messageType MessageType
		wantValid   bool
		wantSystem  bool
	}{
		{name: "text", messageType: MessageTypeText, wantValid: true},
		{name: "image", messageType: MessageTypeImage, wantValid: true},
		{name: "audio", messageType: MessageTypeAudio, wantValid: true},
		{name: "video", messageType: MessageTypeVideo, wantValid: true},
		{name: "file", messageType: MessageTypeFile, wantValid: true},
		{name: "location", messageType: MessageTypeLocation, wantValid: true},
		{name: "system", messageType: MessageTypeSystem, wantValid: true, wantSystem: true},
		{name: "lowercase", messageType: "text", wantValid: false},
		{name: "unknown", messageType: "STICKER", wantValid: false},
		{name: "empty", messageType: "", wantValid: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.messageType.Valid(); got != tc.wantValid {
				t.Errorf("%q.Valid() = %v, want %v", tc.messageType, got, tc.wantValid)
			}
			if got := tc.messageType.IsSystem(); got != tc.wantSystem {
				t.Errorf("%q.IsSystem() = %v, want %v", tc.messageType, got, tc.wantSystem)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: positive
func TestMessageValidation(t *testing.T) {
	validImageMeta := MessageMeta{Width: testPtr(640), Height: testPtr(480)}
	validAudioMeta := MessageMeta{DurationMS: testPtr[int64](1500)}
	validVideoMeta := MessageMeta{Width: testPtr(1920), Height: testPtr(1080), DurationMS: testPtr[int64](60000)}
	validFileMeta := MessageMeta{FileName: testPtr("report.pdf"), SizeBytes: testPtr[int64](1024)}
	validLocationMeta := MessageMeta{Latitude: testPtr(31.2304), Longitude: testPtr(121.4737)}

	cases := []struct {
		name     string
		msgType  MessageType
		content  string
		meta     MessageMeta
		internal bool
		wantErr  bool
		wantMeta string
	}{
		{
			name:     "valid text",
			msgType:  MessageTypeText,
			content:  "hello world",
			wantMeta: `{}`,
		},
		{
			name:     "valid text with unicode and newline",
			msgType:  MessageTypeText,
			content:  "第一行\nsecond line",
			wantMeta: `{}`,
		},
		{
			name:     "valid text exact 64 kib",
			msgType:  MessageTypeText,
			content:  strings.Repeat("a", MaxTextContentBytes),
			wantMeta: `{}`,
		},
		{
			name:     "valid image",
			msgType:  MessageTypeImage,
			content:  "https://cdn.example.com/img.png",
			meta:     validImageMeta,
			wantMeta: `{"width":640,"height":480}`,
		},
		{
			name:     "valid image reference exact 2048 bytes",
			msgType:  MessageTypeImage,
			content:  strings.Repeat("r", MaxMediaReferenceBytes),
			meta:     validImageMeta,
			wantMeta: `{"width":640,"height":480}`,
		},
		{
			name:     "valid audio",
			msgType:  MessageTypeAudio,
			content:  "https://cdn.example.com/voice.m4a",
			meta:     validAudioMeta,
			wantMeta: `{"duration_ms":1500}`,
		},
		{
			name:     "valid video",
			msgType:  MessageTypeVideo,
			content:  "https://cdn.example.com/clip.mp4",
			meta:     validVideoMeta,
			wantMeta: `{"width":1920,"height":1080,"duration_ms":60000}`,
		},
		{
			name:     "valid file",
			msgType:  MessageTypeFile,
			content:  "https://cdn.example.com/report.pdf",
			meta:     validFileMeta,
			wantMeta: `{"file_name":"report.pdf","size_bytes":1024}`,
		},
		{
			name:     "valid file with spaces",
			msgType:  MessageTypeFile,
			content:  "https://cdn.example.com/my-report.pdf",
			meta:     MessageMeta{FileName: testPtr("my report.pdf"), SizeBytes: testPtr[int64](2048)},
			wantMeta: `{"file_name":"my report.pdf","size_bytes":2048}`,
		},
		{
			name:     "valid location",
			msgType:  MessageTypeLocation,
			content:  "Shanghai",
			meta:     validLocationMeta,
			wantMeta: `{"latitude":31.2304,"longitude":121.4737}`,
		},
		{
			name:     "valid location boundary",
			msgType:  MessageTypeLocation,
			content:  "south west corner",
			meta:     MessageMeta{Latitude: testPtr(-90.0), Longitude: testPtr(-180.0)},
			wantMeta: `{"latitude":-90,"longitude":-180}`,
		},
		{
			name:     "valid location zero coordinates",
			msgType:  MessageTypeLocation,
			content:  "null island",
			meta:     MessageMeta{Latitude: testPtr(0.0), Longitude: testPtr(0.0)},
			wantMeta: `{"latitude":0,"longitude":0}`,
		},
		{
			name:     "valid internal system",
			msgType:  MessageTypeSystem,
			content:  "conversation created",
			internal: true,
			wantMeta: `{}`,
		},
		{
			name:     "valid internal system exact 64 kib",
			msgType:  MessageTypeSystem,
			content:  strings.Repeat("s", MaxSystemContentBytes),
			internal: true,
			wantMeta: `{}`,
		},
		{
			name:    "unknown message type",
			msgType: MessageType("STICKER"),
			content: "payload",
			wantErr: true,
		},
		{
			name:    "empty text",
			msgType: MessageTypeText,
			content: "",
			wantErr: true,
		},
		{
			name:    "invalid utf8 text",
			msgType: MessageTypeText,
			content: string([]byte{0xff, 0xfe}),
			wantErr: true,
		},
		{
			name:    "nul byte text",
			msgType: MessageTypeText,
			content: "hello\x00world",
			wantErr: true,
		},
		{
			name:    "text over 64 kib",
			msgType: MessageTypeText,
			content: strings.Repeat("a", MaxTextContentBytes+1),
			wantErr: true,
		},
		{
			name:    "image empty reference",
			msgType: MessageTypeImage,
			content: "",
			meta:    validImageMeta,
			wantErr: true,
		},
		{
			name:    "image reference over 2048 bytes",
			msgType: MessageTypeImage,
			content: strings.Repeat("r", MaxMediaReferenceBytes+1),
			meta:    validImageMeta,
			wantErr: true,
		},
		{
			name:    "image reference with control character",
			msgType: MessageTypeImage,
			content: "https://cdn.example.com/img\n.png",
			meta:    validImageMeta,
			wantErr: true,
		},
		{
			name:    "public system rejected",
			msgType: MessageTypeSystem,
			content: "client attempted system",
			wantErr: true,
		},
		{
			name:     "internal system over 64 kib",
			msgType:  MessageTypeSystem,
			content:  strings.Repeat("s", MaxSystemContentBytes+1),
			internal: true,
			wantErr:  true,
		},
		{
			name:     "internal system with meta rejected",
			msgType:  MessageTypeSystem,
			content:  "system",
			meta:     MessageMeta{Width: testPtr(1)},
			internal: true,
			wantErr:  true,
		},
		{
			name:    "text with meta rejected",
			msgType: MessageTypeText,
			content: "hello",
			meta:    MessageMeta{Width: testPtr(1)},
			wantErr: true,
		},
		{
			name:    "image missing width",
			msgType: MessageTypeImage,
			content: "https://cdn.example.com/img.png",
			meta:    MessageMeta{Height: testPtr(480)},
			wantErr: true,
		},
		{
			name:    "image missing height",
			msgType: MessageTypeImage,
			content: "https://cdn.example.com/img.png",
			meta:    MessageMeta{Width: testPtr(640)},
			wantErr: true,
		},
		{
			name:    "image zero width",
			msgType: MessageTypeImage,
			content: "https://cdn.example.com/img.png",
			meta:    MessageMeta{Width: testPtr(0), Height: testPtr(480)},
			wantErr: true,
		},
		{
			name:    "image negative height",
			msgType: MessageTypeImage,
			content: "https://cdn.example.com/img.png",
			meta:    MessageMeta{Width: testPtr(640), Height: testPtr(-1)},
			wantErr: true,
		},
		{
			name:    "image with audio meta rejected",
			msgType: MessageTypeImage,
			content: "https://cdn.example.com/img.png",
			meta:    MessageMeta{Width: testPtr(640), Height: testPtr(480), DurationMS: testPtr[int64](1000)},
			wantErr: true,
		},
		{
			name:    "audio missing duration",
			msgType: MessageTypeAudio,
			content: "https://cdn.example.com/voice.m4a",
			wantErr: true,
		},
		{
			name:    "audio zero duration",
			msgType: MessageTypeAudio,
			content: "https://cdn.example.com/voice.m4a",
			meta:    MessageMeta{DurationMS: testPtr[int64](0)},
			wantErr: true,
		},
		{
			name:    "audio negative duration",
			msgType: MessageTypeAudio,
			content: "https://cdn.example.com/voice.m4a",
			meta:    MessageMeta{DurationMS: testPtr[int64](-5)},
			wantErr: true,
		},
		{
			name:    "audio with image meta rejected",
			msgType: MessageTypeAudio,
			content: "https://cdn.example.com/voice.m4a",
			meta:    MessageMeta{Width: testPtr(10), DurationMS: testPtr[int64](1000)},
			wantErr: true,
		},
		{
			name:    "video missing width",
			msgType: MessageTypeVideo,
			content: "https://cdn.example.com/clip.mp4",
			meta:    MessageMeta{Height: testPtr(1080), DurationMS: testPtr[int64](60000)},
			wantErr: true,
		},
		{
			name:    "video missing height",
			msgType: MessageTypeVideo,
			content: "https://cdn.example.com/clip.mp4",
			meta:    MessageMeta{Width: testPtr(1920), DurationMS: testPtr[int64](60000)},
			wantErr: true,
		},
		{
			name:    "video missing duration",
			msgType: MessageTypeVideo,
			content: "https://cdn.example.com/clip.mp4",
			meta:    MessageMeta{Width: testPtr(1920), Height: testPtr(1080)},
			wantErr: true,
		},
		{
			name:    "video with file meta rejected",
			msgType: MessageTypeVideo,
			content: "https://cdn.example.com/clip.mp4",
			meta: MessageMeta{
				Width: testPtr(1920), Height: testPtr(1080), DurationMS: testPtr[int64](60000),
				FileName: testPtr("clip.mp4"),
			},
			wantErr: true,
		},
		{
			name:    "file missing name",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta:    MessageMeta{SizeBytes: testPtr[int64](1024)},
			wantErr: true,
		},
		{
			name:    "file empty name",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta:    MessageMeta{FileName: testPtr(""), SizeBytes: testPtr[int64](1024)},
			wantErr: true,
		},
		{
			name:    "file padded name",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta:    MessageMeta{FileName: testPtr(" report.pdf "), SizeBytes: testPtr[int64](1024)},
			wantErr: true,
		},
		{
			name:    "file name with control character",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta:    MessageMeta{FileName: testPtr("report\n.pdf"), SizeBytes: testPtr[int64](1024)},
			wantErr: true,
		},
		{
			name:    "file invalid utf8 name",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta:    MessageMeta{FileName: testPtr(string([]byte{0xff})), SizeBytes: testPtr[int64](1024)},
			wantErr: true,
		},
		{
			name:    "file missing size",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta:    MessageMeta{FileName: testPtr("report.pdf")},
			wantErr: true,
		},
		{
			name:    "file zero size",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta:    MessageMeta{FileName: testPtr("report.pdf"), SizeBytes: testPtr[int64](0)},
			wantErr: true,
		},
		{
			name:    "file negative size",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta:    MessageMeta{FileName: testPtr("report.pdf"), SizeBytes: testPtr[int64](-1)},
			wantErr: true,
		},
		{
			name:    "file with image meta rejected",
			msgType: MessageTypeFile,
			content: "https://cdn.example.com/report.pdf",
			meta: MessageMeta{
				Width: testPtr(640), FileName: testPtr("report.pdf"), SizeBytes: testPtr[int64](1024),
			},
			wantErr: true,
		},
		{
			name:    "location missing latitude",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta:    MessageMeta{Longitude: testPtr(121.4737)},
			wantErr: true,
		},
		{
			name:    "location missing longitude",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta:    MessageMeta{Latitude: testPtr(31.2304)},
			wantErr: true,
		},
		{
			name:    "location latitude over max",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta:    MessageMeta{Latitude: testPtr(90.0001), Longitude: testPtr(0.0)},
			wantErr: true,
		},
		{
			name:    "location latitude below min",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta:    MessageMeta{Latitude: testPtr(-90.0001), Longitude: testPtr(0.0)},
			wantErr: true,
		},
		{
			name:    "location longitude over max",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta:    MessageMeta{Latitude: testPtr(0.0), Longitude: testPtr(180.0001)},
			wantErr: true,
		},
		{
			name:    "location longitude below min",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta:    MessageMeta{Latitude: testPtr(0.0), Longitude: testPtr(-180.0001)},
			wantErr: true,
		},
		{
			name:    "location NaN latitude",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta:    MessageMeta{Latitude: testPtr(math.NaN()), Longitude: testPtr(0.0)},
			wantErr: true,
		},
		{
			name:    "location infinite longitude",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta:    MessageMeta{Latitude: testPtr(0.0), Longitude: testPtr(math.Inf(1))},
			wantErr: true,
		},
		{
			name:    "location with width meta rejected",
			msgType: MessageTypeLocation,
			content: "Shanghai",
			meta: MessageMeta{
				Width: testPtr(10), Latitude: testPtr(31.2304), Longitude: testPtr(121.4737),
			},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				canonical []byte
				err       error
			)
			if tc.internal {
				canonical, err = ValidateInternalMessagePayload(tc.msgType, tc.content, tc.meta)
			} else {
				canonical, err = ValidatePublicMessagePayload(tc.msgType, tc.content, tc.meta)
			}
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidRequest) {
					t.Fatalf("validation error = %v, want ErrInvalidRequest", err)
				}
				if canonical != nil {
					t.Fatalf("canonical meta = %q on error, want nil", canonical)
				}
				return
			}
			if err != nil {
				t.Fatalf("validation unexpected error: %v", err)
			}
			if string(canonical) != tc.wantMeta {
				t.Fatalf("canonical meta = %s, want %s", canonical, tc.wantMeta)
			}
		})
	}
}

// Req: 消息发送、分页与不可变存储
// Type: negative
func TestMessageValidation_CanonicalMetaLimitBoundary(t *testing.T) {
	base, err := json.Marshal(MessageMeta{FileName: testPtr(""), SizeBytes: testPtr[int64](1)})
	if err != nil {
		t.Fatalf("marshal base meta: %v", err)
	}
	nameLength := MaxCanonicalMetaBytes - len(base)
	if nameLength <= 0 {
		t.Fatalf("base meta size %d leaves no room for file name", len(base))
	}

	atLimitMeta := MessageMeta{
		FileName:  testPtr(strings.Repeat("a", nameLength)),
		SizeBytes: testPtr[int64](1),
	}
	canonical, err := ValidatePublicMessagePayload(MessageTypeFile, "file://report.bin", atLimitMeta)
	if err != nil {
		t.Fatalf("canonical meta at %d bytes rejected: %v", MaxCanonicalMetaBytes, err)
	}
	if len(canonical) != MaxCanonicalMetaBytes {
		t.Fatalf("canonical meta length = %d, want %d", len(canonical), MaxCanonicalMetaBytes)
	}

	overLimitMeta := MessageMeta{
		FileName:  testPtr(strings.Repeat("a", nameLength+1)),
		SizeBytes: testPtr[int64](1),
	}
	over, err := ValidatePublicMessagePayload(MessageTypeFile, "file://report.bin", overLimitMeta)
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("canonical meta over %d bytes error = %v, want ErrInvalidRequest", MaxCanonicalMetaBytes, err)
	}
	if over != nil {
		t.Fatalf("canonical meta = %q on error, want nil", over)
	}
}
