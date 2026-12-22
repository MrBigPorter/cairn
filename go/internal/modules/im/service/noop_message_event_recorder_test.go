package im

import (
	"context"
	"reflect"
	"testing"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

// Type: positive
func TestNoopMessageEventRecorder_ReturnsNilWithoutMutatingEvent(t *testing.T) {
	event := imdomain.MessageCreatedEvent{
		MessageID:           testMessageID,
		AppID:               testAppID,
		ConversationID:      testConversationID,
		Seq:                 1,
		SenderParticipantID: serviceTestStringPtr(testParticipantID),
		Type:                imdomain.MessageTypeText,
		Content:             "hello",
		Meta:                []byte(`{}`),
	}
	want := event
	want.Meta = append([]byte(nil), event.Meta...)

	var recorder imdomain.MessageEventRecorder = NoopMessageEventRecorder{}
	if err := recorder.RecordMessageCreated(context.Background(), event); err != nil {
		t.Fatalf("RecordMessageCreated() error = %v, want nil", err)
	}
	if !reflect.DeepEqual(event, want) {
		t.Fatalf("event = %+v, want unchanged %+v", event, want)
	}
}
