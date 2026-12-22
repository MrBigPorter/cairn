package handler

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MrBigPorter/cairn/go/internal/platform/httpx"
	"github.com/MrBigPorter/cairn/go/internal/platform/logging"
	"github.com/MrBigPorter/cairn/go/internal/platform/requestcontext"
)

const operationLogMessage = "im_operation"

// operationLog emits one metadata-only IM log event per request using the
// allowlisted fields from D3. Invalid input identifiers and message content
// must never be stored in these fields.
type operationLog struct {
	logger         *slog.Logger
	start          time.Time
	appID          string
	principalID    string
	participantID  string
	conversationID string
	messageID      string
	seq            int64
	messageType    string
}

func beginOperation(c *gin.Context) *operationLog {
	return &operationLog{
		logger: logging.FromContext(c.Request.Context()),
		start:  time.Now(),
	}
}

func (l *operationLog) setIdentity(identity requestcontext.Identity) {
	l.appID = identity.AppID
	l.principalID = identity.PrincipalID
	l.participantID = identity.ParticipantID
}

func (l *operationLog) finish(result, errorCode string) {
	attrs := make([]any, 0, 24)
	if l.appID != "" {
		attrs = append(attrs, "app_id", l.appID)
	}
	if l.principalID != "" {
		attrs = append(attrs, "principal_id", l.principalID)
	}
	if l.participantID != "" {
		attrs = append(attrs, "participant_id", l.participantID)
	}
	if l.conversationID != "" {
		attrs = append(attrs, "conversation_id", l.conversationID)
	}
	if l.messageID != "" {
		attrs = append(attrs, "message_id", l.messageID)
	}
	if l.seq > 0 {
		attrs = append(attrs, "seq", l.seq)
	}
	if l.messageType != "" {
		attrs = append(attrs, "type", l.messageType)
	}
	attrs = append(attrs, "result", result)
	if errorCode != "" {
		attrs = append(attrs, "error_code", errorCode)
	}
	attrs = append(attrs, "duration_ms", time.Since(l.start).Milliseconds())
	l.logger.Info(operationLogMessage, attrs...)
}

func failOperation(c *gin.Context, op *operationLog, err error) {
	appErr := ErrorFor(err)
	httpx.WriteMappedError(c, err, appErr)
	op.finish("error", string(appErr.Code))
}
