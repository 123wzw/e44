package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const (
	PG_MSG_QUERY       = 'Q'
	PG_MSG_PARSE       = 'P'
	PG_MSG_BIND        = 'B'
	PG_MSG_EXECUTE     = 'E'
	PG_MSG_DESCRIBE    = 'D'
	PG_MSG_CLOSE       = 'C'
	PG_MSG_COMMAND_COMPLETE = 'C'
	PG_MSG_DATA_ROW    = 'D'
	PG_MSG_ERROR       = 'E'
	PG_MSG_READY_FOR_QUERY = 'Z'
	PG_MSG_PARSE_COMPLETE = '1'
	PG_MSG_BIND_COMPLETE  = '2'
)

const (
	PG_TYPE_BOOL        = 16
	PG_TYPE_BYTEA       = 17
	PG_TYPE_CHAR        = 18
	PG_TYPE_NAME        = 19
	PG_TYPE_INT8        = 20
	PG_TYPE_INT2        = 21
	PG_TYPE_INT4        = 23
	PG_TYPE_TEXT        = 25
	PG_TYPE_OID         = 26
	PG_TYPE_FLOAT4      = 700
	PG_TYPE_FLOAT8      = 701
	PG_TYPE_UNKNOWN    = 705
	PG_TYPE_VARCHAR    = 1043
	PG_TYPE_DATE       = 1082
	PG_TYPE_TIME       = 1083
	PG_TYPE_TIMESTAMP  = 1114
	PG_TYPE_TIMESTAMPTZ = 1184
	PG_TYPE_NUMERIC    = 1700
)

type PGMessage struct {
	MessageType byte
	Length      uint32
	Payload     []byte
}

type PGParseMessage struct {
	StatementName string
	Query         string
	NumParams     int16
	ParamTypes    []uint32
}

type PGBindMessage struct {
	PortalName    string
	StatementName string
	NumParamFormats int16
	ParamFormats  []int16
	NumParams     int16
	ParamValues   []*PGParamValue
	NumResultFormats int16
	ResultFormats []int16
}

type PGParamValue struct {
	IsNull  bool
	Value   []byte
	Format  int16
}

type PGExecuteMessage struct {
	PortalName  string
	MaxRows   uint32
}

type PGPreparedStatement struct {
	Name         string
	Query        string
	NumParams    int
	LastUsed     int64
}

func ParsePGMessage(data []byte) (*PGMessage, error) {
	if len(data) < 5 {
		return nil, errors.New("message too short")
	}

	msg := &PGMessage{}
	msg.MessageType = data[0]
	msg.Length = binary.BigEndian.Uint32(data[1:5])

	if len(data) < int(msg.Length)+1 {
		return nil, errors.New("incomplete message")
	}

	msg.Payload = data[5 : 1+msg.Length]

	return msg, nil
}

func (m *PGMessage) GetQuery() string {
	switch m.MessageType {
	case PG_MSG_QUERY:
		if len(m.Payload) > 0 {
			return string(m.Payload[:len(m.Payload)-1])
		}
	case PG_MSG_PARSE:
		if len(m.Payload) > 0 {
			parts := splitNullTerminated(m.Payload, 2)
			if len(parts) >= 2 {
				return parts[1]
			}
		}
	}
	return ""
}

func (m *PGMessage) GetCommandName() string {
	switch m.MessageType {
	case PG_MSG_QUERY:
		return "QUERY"
	case PG_MSG_PARSE:
		return "PARSE"
	case PG_MSG_BIND:
		return "BIND"
	case PG_MSG_EXECUTE:
		return "EXECUTE"
	case PG_MSG_DESCRIBE:
		return "DESCRIBE"
	case PG_MSG_CLOSE:
		return "CLOSE"
	case PG_MSG_COMMAND_COMPLETE:
		return "COMMAND_COMPLETE"
	case PG_MSG_DATA_ROW:
		return "DATA_ROW"
	case PG_MSG_ERROR:
		return "ERROR"
	case PG_MSG_READY_FOR_QUERY:
		return "READY_FOR_QUERY"
	case PG_MSG_PARSE_COMPLETE:
		return "PARSE_COMPLETE"
	case PG_MSG_BIND_COMPLETE:
		return "BIND_COMPLETE"
	default:
		return fmt.Sprintf("UNKNOWN(%c)", m.MessageType)
	}
}

func ParsePGParseMessage(data []byte) (*PGParseMessage, error) {
	msg, err := ParsePGMessage(data)
	if err != nil {
		return nil, err
	}

	if msg.MessageType != PG_MSG_PARSE {
		return nil, errors.New("not a Parse message")
	}

	parse := &PGParseMessage{}
	parts := splitNullTerminated(msg.Payload, 3)
	if len(parts) >= 1 {
		parse.StatementName = parts[0]
	}
	if len(parts) >= 2 {
		parse.Query = parts[1]
	}

	pos := 0
	for i, s := range parts {
		pos += len(s) + 1
		if i >= 1 {
			break
		}
	}

	if pos+2 <= len(msg.Payload) {
		parse.NumParams = int16(binary.BigEndian.Uint16(msg.Payload[pos : pos+2]))
		pos += 2

		if parse.NumParams > 0 {
			parse.ParamTypes = make([]uint32, parse.NumParams)
			for i := 0; i < int(parse.NumParams) && pos+4 <= len(msg.Payload); i++ {
				parse.ParamTypes[i] = binary.BigEndian.Uint32(msg.Payload[pos : pos+4])
				pos += 4
			}
		}
	}

	return parse, nil
}

func ParsePGBindMessage(data []byte) (*PGBindMessage, error) {
	msg, err := ParsePGMessage(data)
	if err != nil {
		return nil, err
	}

	if msg.MessageType != PG_MSG_BIND {
		return nil, errors.New("not a Bind message")
	}

	bind := &PGBindMessage{}
	pos := 0

	portalNameEnd := indexOfNull(msg.Payload, pos)
	if portalNameEnd >= 0 {
		bind.PortalName = string(msg.Payload[pos:portalNameEnd])
		pos = portalNameEnd + 1
	}

	stmtNameEnd := indexOfNull(msg.Payload, pos)
	if stmtNameEnd >= 0 {
		bind.StatementName = string(msg.Payload[pos:stmtNameEnd])
		pos = stmtNameEnd + 1
	}

	if pos+2 > len(msg.Payload) {
		return bind, nil
	}

	bind.NumParamFormats = int16(binary.BigEndian.Uint16(msg.Payload[pos : pos+2]))
	pos += 2

	if bind.NumParamFormats > 0 {
		bind.ParamFormats = make([]int16, bind.NumParamFormats)
		for i := 0; i < int(bind.NumParamFormats) && pos+2 <= len(msg.Payload); i++ {
			bind.ParamFormats[i] = int16(binary.BigEndian.Uint16(msg.Payload[pos : pos+2]))
			pos += 2
		}
	}

	if pos+2 > len(msg.Payload) {
		return bind, nil
	}

	bind.NumParams = int16(binary.BigEndian.Uint16(msg.Payload[pos : pos+2]))
	pos += 2

	if bind.NumParams > 0 {
		bind.ParamValues = make([]*PGParamValue, bind.NumParams)
		for i := 0; i < int(bind.NumParams); i++ {
			if pos+4 > len(msg.Payload) {
				break
			}
			paramLen := int32(binary.BigEndian.Uint32(msg.Payload[pos : pos+4]))
			pos += 4

			param := &PGParamValue{}
			if paramLen == -1 {
				param.IsNull = true
			} else if paramLen >= 0 && pos+int(paramLen) <= len(msg.Payload) {
				param.Value = make([]byte, paramLen)
				copy(param.Value, msg.Payload[pos:pos+int(paramLen)])
				pos += int(paramLen)
			}

			if i < len(bind.ParamFormats) {
				param.Format = bind.ParamFormats[i]
			}

			bind.ParamValues[i] = param
		}
	}

	if pos+2 <= len(msg.Payload) {
		bind.NumResultFormats = int16(binary.BigEndian.Uint16(msg.Payload[pos : pos+2]))
		pos += 2

		if bind.NumResultFormats > 0 {
			bind.ResultFormats = make([]int16, bind.NumResultFormats)
			for i := 0; i < int(bind.NumResultFormats) && pos+2 <= len(msg.Payload); i++ {
				bind.ResultFormats[i] = int16(binary.BigEndian.Uint16(msg.Payload[pos : pos+2]))
				pos += 2
			}
		}
	}

	return bind, nil
}

func ParsePGExecuteMessage(data []byte) (*PGExecuteMessage, error) {
	msg, err := ParsePGMessage(data)
	if err != nil {
		return nil, err
	}

	if msg.MessageType != PG_MSG_EXECUTE {
		return nil, errors.New("not an Execute message")
	}

	exec := &PGExecuteMessage{}
	pos := 0

	portalNameEnd := indexOfNull(msg.Payload, pos)
	if portalNameEnd >= 0 {
		exec.PortalName = string(msg.Payload[pos:portalNameEnd])
		pos = portalNameEnd + 1
	}

	if pos+4 <= len(msg.Payload) {
		exec.MaxRows = binary.BigEndian.Uint32(msg.Payload[pos : pos+4])
	}

	return exec, nil
}

func (p *PGParamValue) AsString() string {
	if p.IsNull {
		return "NULL"
	}

	if p.Format == 0 {
		return string(p.Value)
	}

	return fmt.Sprintf("%x", p.Value)
}

func (p *PGParamValue) FormatValue(typeOID uint32) string {
	if p.IsNull {
		return "NULL"
	}

	switch typeOID {
	case PG_TYPE_BOOL:
		if len(p.Value) > 0 && p.Value[0] == 1 {
			return "TRUE"
		}
		return "FALSE"
	case PG_TYPE_INT2:
		if len(p.Value) >= 2 {
			return fmt.Sprintf("%d", int16(binary.BigEndian.Uint16(p.Value[:2])))
		}
	case PG_TYPE_INT4:
		if len(p.Value) >= 4 {
			return fmt.Sprintf("%d", int32(binary.BigEndian.Uint32(p.Value[:4])))
		}
	case PG_TYPE_INT8:
		if len(p.Value) >= 8 {
			return fmt.Sprintf("%d", int64(binary.BigEndian.Uint64(p.Value[:8])))
		}
	case PG_TYPE_FLOAT4:
		if len(p.Value) >= 4 {
			bits := binary.BigEndian.Uint32(p.Value[:4])
			return fmt.Sprintf("%f", float32(bits))
		}
	case PG_TYPE_FLOAT8:
		if len(p.Value) >= 8 {
			bits := binary.BigEndian.Uint64(p.Value[:8])
			return fmt.Sprintf("%f", float64(bits))
		}
	case PG_TYPE_TEXT, PG_TYPE_VARCHAR, PG_TYPE_CHAR, PG_TYPE_NAME, PG_TYPE_UNKNOWN:
		return "'" + escapePGString(string(p.Value)) + "'"
	}

	return "'" + escapePGString(string(p.Value)) + "'"
}

func ReplacePGParams(sql string, params []*PGParamValue, paramTypes []uint32) string {
	result := sql
	paramIndex := 0

	for i := 0; i < len(result); i++ {
		if result[i] == '$' && i+1 < len(result)) {
			j := i + 1
			numStr := ""
			for j < len(result)) && result[j] >= '0' && result[j] <= '9' {
				numStr += string(result[j])
				j++
			}

			if numStr != "" {
				num, err := fmt.Sscanf(numStr, "%d", &paramIndex)
				if err == nil && paramIndex >= 1 && paramIndex <= len(params) {
					typeOID := uint32(0)
					if paramIndex-1 < len(paramTypes) {
						typeOID = paramTypes[paramIndex-1]
					}
					paramStr := params[paramIndex-1].FormatValue(typeOID)
					result = result[:i] + paramStr + result[j:]
					i += len(paramStr) - 1
				}
			}
		}
	}

	return result
}

func escapePGString(s string) string {
	s = strings.ReplaceAll(s, "'", "''")
	s = strings.ReplaceAll(s, "\\", "\\\\")
	return s
}

func ParsePGCommandComplete(data []byte) (string, uint64, error) {
	if len(data) < 6 {
		return "", 0, errors.New("command complete message too short")
	}

	if data[0] != PG_MSG_COMMAND_COMPLETE {
		return "", 0, errors.New("not a command complete message")
	}

	tag := string(data[5:])
	tag = strings.TrimRight(tag, "\x00")

	parts := strings.Fields(tag)
	if len(parts) == 0 {
		return tag, 0, nil
	}

	command := parts[0]
	var rows uint64
	if len(parts) >= 2 {
		for _, p := range parts[1:] {
			if n, ok := parseUint(p); ok {
				rows = n
				break
			}
		}
	}

	return command, rows, nil
}

func splitNullTerminated(data []byte, max int) []string {
	var result []string
	start := 0
	count := 0

	for i, b := range data {
		if b == 0 {
			result = append(result, string(data[start:i]))
			start = i + 1
			count++
			if count >= max {
				break
			}
		}
	}

	if start < len(data) && count < max {
		result = append(result, string(data[start:]))
	}

	return result
}

func indexOfNull(data []byte, start int) int {
	for i := start; i < len(data); i++ {
		if data[i] == 0 {
			return i
		}
	}
	return -1
}

func parseUint(s string) (uint64, bool) {
	var n uint64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint64(c-'0')
	}
	return n, true
}

func IsPGQuery(payload string) bool {
	upper := strings.ToUpper(strings.TrimSpace(payload))
	if len(upper) == 0 {
		return false
	}

	keywords := []string{"SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "ALTER", "TRUNCATE", "REPLACE", "MERGE", "CALL", "EXPLAIN", "SHOW", "SET", "GRANT", "REVOKE", "BEGIN", "COMMIT", "ROLLBACK", "SAVEPOINT", "RELEASE", "LOCK", "UNLOCK", "PREPARE", "EXECUTE", "DEALLOCATE"}
	for _, kw := range keywords {
		if strings.HasPrefix(upper, kw) {
			return true
		}
	}
	return false
}

func ExtractPGQueryType(sql string) string {
	upper := strings.ToUpper(strings.TrimSpace(sql))
	words := strings.Fields(upper)
	if len(words) == 0 {
		return "UNKNOWN"
	}

	switch words[0] {
	case "SELECT":
		return "SELECT"
	case "INSERT":
		return "INSERT"
	case "UPDATE":
		return "UPDATE"
	case "DELETE":
		return "DELETE"
	case "CREATE":
		return "CREATE"
	case "DROP":
		return "DROP"
	case "ALTER":
		return "ALTER"
	case "TRUNCATE":
		return "TRUNCATE"
	case "REPLACE":
		return "REPLACE"
	case "MERGE":
		return "MERGE"
	case "CALL":
		return "CALL"
	case "EXPLAIN":
		return "EXPLAIN"
	case "SHOW":
		return "SHOW"
	case "SET":
		return "SET"
	case "GRANT":
		return "GRANT"
	case "REVOKE":
		return "REVOKE"
	case "USE":
		return "USE"
	case "BEGIN", "START":
		return "BEGIN"
	case "COMMIT":
		return "COMMIT"
	case "ROLLBACK":
		return "ROLLBACK"
	case "SAVEPOINT":
		return "SAVEPOINT"
	case "RELEASE":
		return "RELEASE"
	case "LOCK":
		return "LOCK"
	case "UNLOCK":
		return "UNLOCK"
	case "PREPARE":
		return "PREPARE"
	case "EXECUTE":
		return "EXECUTE"
	case "DEALLOCATE":
		return "DEALLOCATE"
	default:
		return words[0]
	}
}
