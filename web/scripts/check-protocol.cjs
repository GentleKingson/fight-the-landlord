// Run from the repository root. Compare the Go and TypeScript declarations with the .proto source.
const { execFileSync } = require('node:child_process');
const { readFileSync, readdirSync } = require('node:fs');
const assert = require('node:assert/strict');
const protobuf = require('protobufjs');
const ts = require('typescript');

const go = JSON.parse(execFileSync('go', ['run', 'scripts/protocol-fields.go'], { encoding: 'utf8' }));
const root = new protobuf.Root();
const dir = 'internal/protocol/proto';
for (const file of readdirSync(dir).filter((f) => f.endsWith('.proto'))) {
  protobuf.parse.filename = file;
  protobuf.parse(readFileSync(dir + '/' + file, 'utf8'), root, { keepCase: true });
}
const messages = root
  .resolveAll()
  .lookup('protocol')
  .nestedArray.filter((m) => m instanceof protobuf.Type && m.name !== 'Message');
const file = 'web/src/protocol/types.ts';
const program = ts.createProgram([file], { types: [], strict: true });
const checker = program.getTypeChecker();
const source = program.getSourceFile(file);
const interfaces = new Map(
  checker.getExportsOfModule(checker.getSymbolAtLocation(source)).map((symbol) => {
    const target = symbol.flags & ts.SymbolFlags.Alias ? checker.getAliasedSymbol(symbol) : symbol;
    return [symbol.name, checker.getDeclaredTypeOfSymbol(target)];
  })
);
const incoming = interfaces.get('IncomingPayloadMap');

function checkKeys(label, fields, keys) {
  const expected = new Set(fields.map((f) => f.name));
  for (const key of keys) assert(expected.delete(key), label + ': unexpected ' + key);
  assert(!expected.size, label + ': missing ' + [...expected].join(', '));
}

checkKeys('Go messages', messages, Object.keys(go));
for (const message of messages) {
  const { name, fieldsArray: fields } = message;
  checkKeys('Go ' + name, fields, Object.keys(go[name]));
  for (const field of fields) {
    const actual = go[name][field.name].replace(/^\*/, '');
    const type = { int: 'int64', float64: 'double', MessageType: 'string' }[actual] ?? actual;
    assert.equal(type, (field.repeated ? '[]' : '') + field.type, 'Go ' + name + '.' + field.name);
  }

  // Client requests use OutgoingPayload (an open record), not IncomingPayloadMap.
  if (message.filename === 'client.proto') continue;
  const wire = name
    .replace(/Payload$/, '')
    .replace(/[A-Z]/g, (c) => '_' + c.toLowerCase())
    .slice(1);
  const symbol = incoming.getProperty(wire);
  const web = name.endsWith('Payload')
    ? symbol && checker.getTypeOfSymbolAtLocation(symbol, source)
    : interfaces.get(name.replace(/DTO$/, 'Dto'));
  assert(web, 'Missing TypeScript declaration for ' + name);
  checkKeys(
    'TypeScript ' + name,
    fields,
    web.getProperties().map((p) => p.name)
  );
  for (const field of fields) {
    const property = web.getProperty(field.name);
    const type = checker.getNonNullableType(checker.getTypeOfSymbolAtLocation(property, source));
    const scalar = { int64: 'number', double: 'number', bool: 'boolean', string: 'string' }[field.type];
    const expected = (scalar ?? field.type.replace(/DTO$/, 'Dto')) + (field.repeated ? '[]' : '');
    const actual = checker.isTypeAssignableTo(type, checker.getStringType())
      ? 'string'
      : checker.typeToString(type);
    assert.equal(actual, expected, 'TypeScript ' + name + '.' + field.name);
  }
}
console.log('Protocol fields checked against ' + messages.length + ' Protobuf messages.');
