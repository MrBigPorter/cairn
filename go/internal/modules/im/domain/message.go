package im

import (
	"encoding/json"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Message content and metadata limits.
const (
	MaxTextContentBytes    = 64 * 1024
	MaxSystemContentBytes  = 64 * 1024
	MaxMediaReferenceBytes = 2048
	MaxCanonicalMetaBytes  = 8 * 1024
)

// History pagination defaults and bounds.
const (
	MinHistoryLimit     = 1
	DefaultHistoryLimit = 50
	MaxHistoryLimit     = 100
)

const (
	metaFieldWidth uint8 = 1 << iota
	metaFieldHeight
	metaFieldDurationMS
	metaFieldFileName
	metaFieldSizeBytes
	metaFieldLatitude
	metaFieldLongitude
)

// MessageType is the string type of an immutable IM message.
type MessageType string

const (
	MessageTypeText     MessageType = "TEXT"
	MessageTypeImage    MessageType = "IMAGE"
	MessageTypeAudio    MessageType = "AUDIO"
	MessageTypeVideo    MessageType = "VIDEO"
	MessageTypeFile     MessageType = "FILE"
	MessageTypeLocation MessageType = "LOCATION"
	MessageTypeSystem   MessageType = "SYSTEM"
)

// Valid reports whether t is a known message type.
func (t MessageType) Valid() bool {
	switch t {
	case MessageTypeText, MessageTypeImage, MessageTypeAudio, MessageTypeVideo,
		MessageTypeFile, MessageTypeLocation, MessageTypeSystem:
		return true
	default:
		return false
	}
}

// IsSystem reports whether t is the trusted internal SYSTEM message type.
func (t MessageType) IsSystem() bool {
	return t == MessageTypeSystem
}

// Message is one immutable message fact. Meta holds canonical JSON metadata
// produced by payload validation. SenderParticipantID is nil only for SYSTEM.
type Message struct {
	ID                  string
	AppID               string
	ConversationID      string
	Seq                 int64
	SenderParticipantID *string
	Type                MessageType
	Content             string
	Meta                []byte
	CreatedAt           time.Time
}

// MessageMeta is the strict, type-specific metadata union for TEXT, IMAGE,
// AUDIO, VIDEO, FILE, LOCATION, and SYSTEM messages. Pointer fields distinguish
// omitted values from valid zero coordinates, and JSON tags define the
// canonical serialization used for storage and request hashing.
type MessageMeta struct {
	Width      *int     `json:"width,omitempty"`
	Height     *int     `json:"height,omitempty"`
	DurationMS *int64   `json:"duration_ms,omitempty"`
	FileName   *string  `json:"file_name,omitempty"`
	SizeBytes  *int64   `json:"size_bytes,omitempty"`
	Latitude   *float64 `json:"latitude,omitempty"`
	Longitude  *float64 `json:"longitude,omitempty"`
}

// ValidatePublicMessagePayload validates a payload received from a public send
// endpoint. SYSTEM messages are rejected because they may only be produced by
// trusted internal paths. It returns canonical metadata JSON bytes.
func ValidatePublicMessagePayload(messageType MessageType, content string, meta MessageMeta) ([]byte, error) {
	if messageType == MessageTypeSystem {
		return nil, ErrInvalidRequest
	}
	return validateMessagePayload(messageType, content, meta)
}

// ValidateInternalMessagePayload validates a payload produced by a trusted
// internal path, which is the only place SYSTEM messages may be created. It
// returns canonical metadata JSON bytes.
func ValidateInternalMessagePayload(messageType MessageType, content string, meta MessageMeta) ([]byte, error) {
	return validateMessagePayload(messageType, content, meta)
}

func validateMessagePayload(messageType MessageType, content string, meta MessageMeta) ([]byte, error) {
	if !messageType.Valid() {
		return nil, ErrInvalidRequest
	}
	if err := validateMessageContent(messageType, content); err != nil {
		return nil, err
	}
	if err := validateMessageMeta(messageType, meta); err != nil {
		return nil, err
	}
	canonical, err := json.Marshal(meta)
	if err != nil {
		return nil, NewDomainError(ErrorCodeInternal, err)
	}
	if len(canonical) > MaxCanonicalMetaBytes {
		return nil, ErrInvalidRequest
	}
	return canonical, nil
}

func validateMessageContent(messageType MessageType, content string) error {
	if content == "" || !utf8.ValidString(content) || strings.IndexByte(content, 0) >= 0 {
		return ErrInvalidRequest
	}
	switch messageType {
	case MessageTypeText:
		if len(content) > MaxTextContentBytes {
			return ErrInvalidRequest
		}
	case MessageTypeSystem:
		if len(content) > MaxSystemContentBytes {
			return ErrInvalidRequest
		}
	default:
		if len(content) > MaxMediaReferenceBytes || containsControl(content) {
			return ErrInvalidRequest
		}
	}
	return nil
}

func validateMessageMeta(messageType MessageType, meta MessageMeta) error {
	mask := meta.fieldMask()
	switch messageType {
	case MessageTypeText, MessageTypeSystem:
		if mask != 0 {
			return ErrInvalidRequest
		}
	case MessageTypeImage:
		if mask != metaFieldWidth|metaFieldHeight {
			return ErrInvalidRequest
		}
		if *meta.Width <= 0 || *meta.Height <= 0 {
			return ErrInvalidRequest
		}
	case MessageTypeAudio:
		if mask != metaFieldDurationMS || *meta.DurationMS <= 0 {
			return ErrInvalidRequest
		}
	case MessageTypeVideo:
		if mask != metaFieldWidth|metaFieldHeight|metaFieldDurationMS {
			return ErrInvalidRequest
		}
		if *meta.Width <= 0 || *meta.Height <= 0 || *meta.DurationMS <= 0 {
			return ErrInvalidRequest
		}
	case MessageTypeFile:
		if mask != metaFieldFileName|metaFieldSizeBytes {
			return ErrInvalidRequest
		}
		if !validFileName(*meta.FileName) || *meta.SizeBytes <= 0 {
			return ErrInvalidRequest
		}
	case MessageTypeLocation:
		if mask != metaFieldLatitude|metaFieldLongitude {
			return ErrInvalidRequest
		}
		latitude := *meta.Latitude
		longitude := *meta.Longitude
		if math.IsNaN(latitude) || math.IsInf(latitude, 0) || latitude < -90 || latitude > 90 {
			return ErrInvalidRequest
		}
		if math.IsNaN(longitude) || math.IsInf(longitude, 0) || longitude < -180 || longitude > 180 {
			return ErrInvalidRequest
		}
	default:
		return ErrInvalidRequest
	}
	return nil
}

func (m MessageMeta) fieldMask() uint8 {
	var mask uint8
	if m.Width != nil {
		mask |= metaFieldWidth
	}
	if m.Height != nil {
		mask |= metaFieldHeight
	}
	if m.DurationMS != nil {
		mask |= metaFieldDurationMS
	}
	if m.FileName != nil {
		mask |= metaFieldFileName
	}
	if m.SizeBytes != nil {
		mask |= metaFieldSizeBytes
	}
	if m.Latitude != nil {
		mask |= metaFieldLatitude
	}
	if m.Longitude != nil {
		mask |= metaFieldLongitude
	}
	return mask
}

func validFileName(name string) bool {
	if name == "" || !utf8.ValidString(name) || strings.TrimSpace(name) != name {
		return false
	}
	return !containsControl(name)
}

func containsControl(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
