package codec

import (
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/palemoky/fight-the-landlord/internal/protocol"
	payloadconv "github.com/palemoky/fight-the-landlord/internal/protocol/convert/payload"
	"github.com/palemoky/fight-the-landlord/internal/protocol/pb"
)

// 直接使用 protoc 生成的枚举，避免另行解析 .proto 和维护映射文件。
var (
	messageNames = make(map[pb.MessageType]protocol.MessageType, len(pb.MessageType_name))
	messageTypes = make(map[protocol.MessageType]pb.MessageType, len(pb.MessageType_name))
)

func init() {
	for id, name := range pb.MessageType_name {
		key := protocol.MessageType(strings.ToLower(strings.TrimPrefix(name, "MSG_")))
		messageNames[pb.MessageType(id)] = key
		messageTypes[key] = pb.MessageType(id)
	}
}

// NewMessage 创建一个新消息
// 注意: 使用完毕后应调用 PutMessage 归还对象到池
func NewMessage(msgType protocol.MessageType, payload any) (*protocol.Message, error) {
	data, err := payloadconv.EncodePayload(msgType, payload)
	if err != nil {
		return nil, err
	}
	msg := GetMessage()
	msg.Type = msgType
	msg.Payload = data
	return msg, nil
}

// MustNewMessage 创建消息，失败时 panic
func MustNewMessage(msgType protocol.MessageType, payload any) *protocol.Message {
	msg, err := NewMessage(msgType, payload)
	if err != nil {
		panic(err)
	}
	return msg
}

// Encode 将消息编码为 Protobuf 字节
func Encode(m *protocol.Message) ([]byte, error) {
	kind, ok := messageTypes[m.Type]
	if !ok || kind == pb.MessageType_MSG_UNKNOWN {
		return nil, fmt.Errorf("unknown message type %q", m.Type)
	}

	pbMsg := GetPBMessage()
	defer PutPBMessage(pbMsg)

	pbMsg.Type = kind
	pbMsg.Payload = m.Payload // Protobuf payload

	return proto.Marshal(pbMsg)
}

// Decode 从 Protobuf 字节解码消息
// 注意: 使用完毕后应调用 PutMessage 归还对象到池
func Decode(data []byte) (*protocol.Message, error) {
	pbMsg := GetPBMessage()
	defer PutPBMessage(pbMsg)

	if err := proto.Unmarshal(data, pbMsg); err != nil {
		return nil, err
	}

	msg := GetMessage()
	msg.Type = messageNames[pbMsg.Type]
	if msg.Type == "" {
		msg.Type = "unknown"
	}
	msg.Payload = append([]byte(nil), pbMsg.Payload...) // 复制 payload 避免引用

	return msg, nil
}

// ParsePayload 解析消息的 Payload 到指定类型
func ParsePayload[T any](msg *protocol.Message) (*T, error) {
	var payload T
	if err := payloadconv.DecodePayload(msg.Type, msg.Payload, &payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

// NewErrorMessage 创建错误消息
func NewErrorMessage(code int) *protocol.Message {
	return NewErrorMessageWithText(code, protocol.ErrorMessages[code])
}

// NewErrorMessageWithText 创建带自定义文本的错误消息
func NewErrorMessageWithText(code int, text string) *protocol.Message {
	return NewRequestError("", code, text)
}

// NewRequestError associates a rejection with the request that failed.
func NewRequestError(request protocol.MessageType, code int, text string) *protocol.Message {
	return MustNewMessage(protocol.MsgError, protocol.ErrorPayload{Code: code, Message: text, RequestType: request})
}
