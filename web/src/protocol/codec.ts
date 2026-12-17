import {
  MessageType as ProtoMessageType,
  decodeMessage as decodeProtoEnvelope,
  encodeMessage as encodeProtoEnvelope,
  staticMessageCodecs,
  type StaticPayloadCodec
} from './proto.generated';
import type { IncomingMessage, MessageType, OutgoingPayload } from './types';

const enumToType = new Map<number, string>();
const typeToEnum = new Map<string, number>();

for (const [name, value] of Object.entries(ProtoMessageType)) {
  const wireName = name.replace(/^MSG_/, '').toLowerCase();
  enumToType.set(value, wireName);
  typeToEnum.set(wireName, value);
}

typeToEnum.set('maintenance_pull', ProtoMessageType.MSG_MAINTENANCE_STATUS);
typeToEnum.set('maintenance_push', ProtoMessageType.MSG_MAINTENANCE);
enumToType.set(ProtoMessageType.MSG_MAINTENANCE_STATUS, 'maintenance_pull');
enumToType.set(ProtoMessageType.MSG_MAINTENANCE, 'maintenance_push');

const payloadTypes = new Map<string, StaticPayloadCodec>();
for (const [name, codec] of Object.entries(staticMessageCodecs)) {
  if (!name.endsWith('Payload')) continue;
  const type = name
    .slice(0, -'Payload'.length)
    .replace(/([a-z0-9])([A-Z])/g, '$1_$2')
    .toLowerCase();
  payloadTypes.set(type, codec);
}
// 这些消息共用同一份载荷。
payloadTypes.set('pass', staticMessageCodecs.PlayCardsPayload);
payloadTypes.set('maintenance_push', staticMessageCodecs.MaintenancePayload);
payloadTypes.set('maintenance_pull', staticMessageCodecs.MaintenanceStatusPayload);

/** Encodes a client message into a binary protobuf envelope. */
export function encodeMessage(
  type: MessageType | string,
  payload?: OutgoingPayload
): Uint8Array<ArrayBufferLike> {
  const enumValue = typeToEnum.get(type) ?? ProtoMessageType.MSG_UNKNOWN;
  const payloadCodec = payloadTypes.get(type);
  let payloadBytes: Uint8Array<ArrayBufferLike> = new Uint8Array();

  if (payload && payloadCodec) {
    payloadBytes = payloadCodec.encode(payload);
  } else if (payload) {
    payloadBytes = new TextEncoder().encode(JSON.stringify(payload));
  }

  return encodeProtoEnvelope({ type: enumValue, payload: payloadBytes }).finish();
}

/** Decodes a binary protobuf envelope from the server into a typed message. */
export function decodeMessage(data: ArrayBuffer | Uint8Array): IncomingMessage {
  const buffer = ArrayBuffer.isView(data)
    ? new Uint8Array(data.buffer, data.byteOffset, data.byteLength)
    : new Uint8Array(data);
  const decoded = decodeProtoEnvelope(buffer) as { type: number; payload?: Uint8Array };
  const type = enumToType.get(decoded.type) ?? 'unknown';
  const payload = decodePayload(type, decoded.payload);
  // Wire type string dynamically indexes IncomingPayloadMap variants.
  return { type, payload } as IncomingMessage;
}

function decodePayload(type: string, bytes?: Uint8Array): unknown {
  const raw = bytes ?? new Uint8Array(0);
  const payloadCodec = payloadTypes.get(type);
  if (payloadCodec) {
    return payloadCodec.decode(raw);
  }
  if (raw.length === 0) return {};

  try {
    return JSON.parse(new TextDecoder().decode(raw));
  } catch {
    return { _raw: Array.from(raw) };
  }
}
