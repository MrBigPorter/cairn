package handler

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
	"github.com/MrBigPorter/cairn/go/internal/platform/database"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

func invalidRequest() error {
	return apperror.New(apperror.CodeInvalidRequest)
}

func requireIdentity(c *gin.Context) (requestcontext.Identity, error) {
	identity, ok := requestcontext.IdentityFromContext(c.Request.Context())
	if !ok || strings.TrimSpace(identity.AppID) == "" ||
		strings.TrimSpace(identity.PrincipalID) == "" ||
		strings.TrimSpace(identity.ParticipantID) == "" {
		return requestcontext.Identity{}, apperror.New(apperror.CodeUnauthorized)
	}
	return identity, nil
}

func conversationIDFromPath(c *gin.Context) (string, error) {
	conversationID := c.Param(conversationIDParam)
	if !database.IsUUID(conversationID) {
		return "", invalidRequest()
	}
	return conversationID, nil
}

func extractIdempotencyKey(c *gin.Context) (string, error) {
	values := c.Request.Header.Values("Idempotency-Key")
	if len(values) != 1 || !imdomain.ValidIdempotencyKey(values[0]) {
		return "", invalidRequest()
	}
	return values[0], nil
}

func requestQuery(c *gin.Context) (url.Values, error) {
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, invalidRequest()
	}
	for key, items := range values {
		if key == "" || len(items) != 1 || items[0] == "" {
			return nil, invalidRequest()
		}
	}
	return values, nil
}

// singleQueryValue returns a query parameter only when it occurs exactly once
// with a non-empty value.
func singleQueryValue(values url.Values, key string) (string, bool, error) {
	items, present := values[key]
	if !present {
		return "", false, nil
	}
	if len(items) != 1 || items[0] == "" {
		return "", true, invalidRequest()
	}
	return items[0], true, nil
}

func parsePositiveDecimal(raw string) (int64, error) {
	if raw == "" {
		return 0, invalidRequest()
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, invalidRequest()
		}
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, invalidRequest()
	}
	return value, nil
}

func parseLimitQuery(values url.Values, min, max int) (int, error) {
	raw, present, err := singleQueryValue(values, "limit")
	if err != nil || !present {
		return 0, err
	}
	value, err := parsePositiveDecimal(raw)
	if err != nil || value < int64(min) || value > int64(max) {
		return 0, invalidRequest()
	}
	return int(value), nil
}

func parseConversationListQuery(values url.Values) (*time.Time, string, int, error) {
	activityRaw, activityPresent, err := singleQueryValue(values, "before_activity_at")
	if err != nil {
		return nil, "", 0, err
	}
	conversationRaw, conversationPresent, err := singleQueryValue(values, "before_conversation_id")
	if err != nil {
		return nil, "", 0, err
	}
	if activityPresent != conversationPresent {
		return nil, "", 0, invalidRequest()
	}
	limit, err := parseLimitQuery(values, imdomain.MinConversationListLimit, imdomain.MaxConversationListLimit)
	if err != nil {
		return nil, "", 0, err
	}
	var beforeActivityAt *time.Time
	var beforeConversationID string
	if activityPresent {
		parsed, err := time.Parse(time.RFC3339Nano, activityRaw)
		if err != nil || !database.IsUUID(conversationRaw) {
			return nil, "", 0, invalidRequest()
		}
		utc := parsed.UTC()
		beforeActivityAt = &utc
		beforeConversationID = conversationRaw
	}
	return beforeActivityAt, beforeConversationID, limit, nil
}

func parseMessageHistoryQuery(values url.Values) (*int64, *int64, int, error) {
	afterRaw, afterPresent, err := singleQueryValue(values, "after_seq")
	if err != nil {
		return nil, nil, 0, err
	}
	beforeRaw, beforePresent, err := singleQueryValue(values, "before_seq")
	if err != nil {
		return nil, nil, 0, err
	}
	if afterPresent && beforePresent {
		return nil, nil, 0, invalidRequest()
	}
	limit, err := parseLimitQuery(values, imdomain.MinHistoryLimit, imdomain.MaxHistoryLimit)
	if err != nil {
		return nil, nil, 0, err
	}
	var afterSeq *int64
	var beforeSeq *int64
	if afterPresent {
		parsed, err := parsePositiveDecimal(afterRaw)
		if err != nil {
			return nil, nil, 0, err
		}
		afterSeq = &parsed
	}
	if beforePresent {
		parsed, err := parsePositiveDecimal(beforeRaw)
		if err != nil {
			return nil, nil, 0, err
		}
		beforeSeq = &parsed
	}
	return afterSeq, beforeSeq, limit, nil
}
