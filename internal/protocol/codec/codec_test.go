package codec

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
)

func TestNewMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		msgType     protocol.MessageType
		payload     any
		expectError bool
	}{
		{
			name:        "nil payload",
			msgType:     protocol.MsgPing,
			payload:     nil,
			expectError: false,
		},
		{
			name:    "with PingPayload",
			msgType: protocol.MsgPing,
			payload: protocol.PingPayload{
				Timestamp: 12345,
			},
			expectError: false,
		},
		{
			name:    "with JoinRoomPayload",
			msgType: protocol.MsgJoinRoom,
			payload: protocol.JoinRoomPayload{
				RoomCode: "123456",
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msg, err := NewMessage(tt.msgType, tt.payload)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, msg)
			} else {
				assert.NoError(t, err)
				require.NotNil(t, msg)
				assert.Equal(t, tt.msgType, msg.Type)
				if tt.payload == nil {
					assert.Nil(t, msg.Payload)
				} else {
					assert.NotNil(t, msg.Payload)
				}
				PutMessage(msg)
			}
		})
	}
}

func TestMustNewMessage(t *testing.T) {
	t.Parallel()

	// Should not panic with valid payload
	msg := MustNewMessage(protocol.MsgPong, protocol.PongPayload{
		ClientTimestamp: 100,
		ServerTimestamp: 200,
	})
	require.NotNil(t, msg)
	assert.Equal(t, protocol.MsgPong, msg.Type)
	PutMessage(msg)
}

func TestEncodeDecode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		msgType protocol.MessageType
		payload any
	}{
		{
			name:    "PingPayload",
			msgType: protocol.MsgPing,
			payload: protocol.PingPayload{Timestamp: 9999},
		},
		{
			name:    "ErrorPayload",
			msgType: protocol.MsgError,
			payload: protocol.ErrorPayload{Code: 1001, Message: "test error"},
		},
		{
			name:    "MaintenancePushPayload",
			msgType: protocol.MsgMaintenancePush,
			payload: protocol.MaintenancePayload{Maintenance: true},
		},
		{
			name:    "MaintenancePullPayload",
			msgType: protocol.MsgMaintenancePull,
			payload: protocol.MaintenanceStatusPayload{Maintenance: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create and encode
			original, err := NewMessage(tt.msgType, tt.payload)
			require.NoError(t, err)
			require.NotNil(t, original)

			encoded, err := Encode(original)
			require.NoError(t, err)
			assert.NotEmpty(t, encoded)

			// Decode
			decoded, err := Decode(encoded)
			require.NoError(t, err)
			require.NotNil(t, decoded)

			assert.Equal(t, original.Type, decoded.Type)
			assert.NotNil(t, decoded.Payload)

			switch tt.msgType {
			case protocol.MsgMaintenancePush:
				got, err := ParsePayload[protocol.MaintenancePayload](decoded)
				require.NoError(t, err)
				assert.True(t, got.Maintenance)
			case protocol.MsgMaintenancePull:
				got, err := ParsePayload[protocol.MaintenanceStatusPayload](decoded)
				require.NoError(t, err)
				assert.True(t, got.Maintenance)
			}

			PutMessage(original)
			PutMessage(decoded)
		})
	}
}

func TestParsePayload(t *testing.T) {
	t.Parallel()

	msg, err := NewMessage(protocol.MsgPing, protocol.PingPayload{Timestamp: 12345})
	require.NoError(t, err)
	require.NotNil(t, msg)

	payload, err := ParsePayload[protocol.PingPayload](msg)
	require.NoError(t, err)
	require.NotNil(t, payload)
	assert.Equal(t, int64(12345), payload.Timestamp)

	PutMessage(msg)
}

func TestNewErrorMessage(t *testing.T) {
	t.Parallel()

	msg := NewErrorMessage(protocol.ErrCodeRoomNotFound)
	require.NotNil(t, msg)
	assert.Equal(t, protocol.MsgError, msg.Type)

	payload, err := ParsePayload[protocol.ErrorPayload](msg)
	require.NoError(t, err)
	assert.Equal(t, protocol.ErrCodeRoomNotFound, payload.Code)
	assert.Equal(t, protocol.ErrorMessages[protocol.ErrCodeRoomNotFound], payload.Message)

	PutMessage(msg)
}

func TestNewErrorMessageWithText(t *testing.T) {
	t.Parallel()

	customText := "自定义错误信息"
	msg := NewErrorMessageWithText(protocol.ErrCodeUnknown, customText)
	require.NotNil(t, msg)
	assert.Equal(t, protocol.MsgError, msg.Type)

	payload, err := ParsePayload[protocol.ErrorPayload](msg)
	require.NoError(t, err)
	assert.Equal(t, protocol.ErrCodeUnknown, payload.Code)
	assert.Equal(t, customText, payload.Message)

	PutMessage(msg)
}

type protocolFrame struct {
	Type    protocol.MessageType
	Payload json.RawMessage
	Frame   []byte
}

// The web codec produced the request, Go produced the two server responses.
func TestCrossLanguageFrames(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/protocol-frames.json")
	require.NoError(t, err)
	var frames []protocolFrame
	require.NoError(t, json.Unmarshal(data, &frames))
	checks := map[protocol.MessageType]func(*testing.T, protocolFrame){
		protocol.MsgPracticeMatch: checkFrame[protocol.PracticeMatchPayload],
		protocol.MsgReconnected:   checkFrame[protocol.ReconnectedPayload],
		protocol.MsgGameOver:      checkFrame[protocol.GameOverPayload],
	}
	for _, f := range frames {
		check := checks[f.Type]
		require.NotNil(t, check, "unexpected or duplicate frame %s", f.Type)
		t.Run(string(f.Type), func(t *testing.T) { check(t, f) })
		delete(checks, f.Type)
	}
	require.Empty(t, checks)
}

func checkFrame[T any](t *testing.T, f protocolFrame) {
	var want T
	require.NoError(t, json.Unmarshal(f.Payload, &want))
	msg, err := Decode(f.Frame)
	require.NoError(t, err)
	defer PutMessage(msg)
	require.Equal(t, f.Type, msg.Type)
	got, err := ParsePayload[T](msg)
	require.NoError(t, err)
	require.Equal(t, want, *got)
	if f.Type != protocol.MsgPracticeMatch {
		response, err := NewMessage(f.Type, want)
		require.NoError(t, err)
		defer PutMessage(response)
		encoded, err := Encode(response)
		require.NoError(t, err)
		require.Equal(t, f.Frame, encoded)
	}
}

func TestEncodeUnknownMessage(t *testing.T) {
	t.Parallel()
	for _, kind := range []protocol.MessageType{"unregistered", "unknown", ""} {
		msg, err := NewMessage(kind, nil)
		require.Error(t, err)
		require.Nil(t, msg)
		data, err := Encode(&protocol.Message{Type: kind})
		require.Error(t, err)
		require.Nil(t, data)
	}
}
