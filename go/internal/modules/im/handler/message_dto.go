package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	serviceim "github.com/MrBigPorter/cairn/go/internal/modules/im/service"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

type messageMetaRequest struct {
	Width      *int     `json:"width"`
	Height     *int     `json:"height"`
	DurationMS *int64   `json:"duration_ms"`
	FileName   *string  `json:"file_name"`
	SizeBytes  *int64   `json:"size_bytes"`
	Latitude   *float64 `json:"latitude"`
	Longitude  *float64 `json:"longitude"`
}

// UnmarshalJSON keeps meta strict: null values and non-object payloads are
// rejected before the domain validator can collapse them to absent fields.
func (req *messageMetaRequest) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("meta must be a JSON object")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return err
	}
	for _, value := range raw {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errors.New("meta fields must not be null")
		}
	}
	type messageMetaRequestAlias messageMetaRequest
	var decoded messageMetaRequestAlias
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*req = messageMetaRequest(decoded)
	return nil
}

type sendMessageRequest struct {
	Type    imdomain.MessageType `json:"type" binding:"required"`
	Content string               `json:"content" binding:"required"`
	Meta    messageMetaRequest   `json:"meta"`
}

func (req sendMessageRequest) validate() error {
	if !req.Type.Valid() || req.Type.IsSystem() {
		return invalidRequest()
	}
	return nil
}

func (req sendMessageRequest) toInput(identity requestcontext.Identity, conversationID, idempotencyKey string) serviceim.SendMessageInput {
	return serviceim.SendMessageInput{
		AppID:          identity.AppID,
		PrincipalID:    identity.PrincipalID,
		ParticipantID:  identity.ParticipantID,
		PrincipalType:  imdomain.ParticipantType(identity.PrincipalType),
		ConversationID: conversationID,
		IdempotencyKey: idempotencyKey,
		Type:           req.Type,
		Content:        req.Content,
		Meta:           metaFromRequest(req.Meta),
	}
}

func metaFromRequest(req messageMetaRequest) imdomain.MessageMeta {
	meta := imdomain.MessageMeta{}
	if req.Width != nil {
		value := *req.Width
		meta.Width = &value
	}
	if req.Height != nil {
		value := *req.Height
		meta.Height = &value
	}
	if req.DurationMS != nil {
		value := *req.DurationMS
		meta.DurationMS = &value
	}
	if req.FileName != nil {
		value := *req.FileName
		meta.FileName = &value
	}
	if req.SizeBytes != nil {
		value := *req.SizeBytes
		meta.SizeBytes = &value
	}
	if req.Latitude != nil {
		value := *req.Latitude
		meta.Latitude = &value
	}
	if req.Longitude != nil {
		value := *req.Longitude
		meta.Longitude = &value
	}
	return meta
}

type messageResponse struct {
	ID                  string          `json:"id"`
	ConversationID      string          `json:"conversation_id"`
	Seq                 int64           `json:"seq"`
	SenderParticipantID *string         `json:"sender_participant_id"`
	Type                string          `json:"type"`
	Content             string          `json:"content"`
	Meta                json.RawMessage `json:"meta"`
	CreatedAt           string          `json:"created_at"`
	IsSelf              bool            `json:"is_self"`
}

func messageResponseFromDomain(message imdomain.Message, isSelf bool) (messageResponse, error) {
	meta, err := canonicalMetaResponse(message.Meta)
	if err != nil {
		return messageResponse{}, err
	}
	return messageResponse{
		ID:                  message.ID,
		ConversationID:      message.ConversationID,
		Seq:                 message.Seq,
		SenderParticipantID: copyStringPointer(message.SenderParticipantID),
		Type:                string(message.Type),
		Content:             message.Content,
		Meta:                meta,
		CreatedAt:           formatTime(message.CreatedAt),
		IsSelf:              isSelf,
	}, nil
}

func canonicalMetaResponse(raw []byte) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`), nil
	}
	if !json.Valid(trimmed) || trimmed[0] != '{' {
		return nil, invalidResponsePayload()
	}
	return json.RawMessage(append([]byte(nil), trimmed...)), nil
}

func isSelfMessage(message imdomain.Message, participantID string) bool {
	return message.SenderParticipantID != nil &&
		strings.EqualFold(*message.SenderParticipantID, participantID)
}
