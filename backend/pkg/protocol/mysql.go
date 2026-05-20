package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	MySQLCOM_QUIT              = 0x01
	MySQLCOM_INIT_DB           = 0x02
	MySQLCOM_QUERY             = 0x03
	MySQLCOM_FIELD_LIST        = 0x04
	MySQLCOM_CREATE_DB         = 0x05
	MySQLCOM_DROP_DB           = 0x06
	MySQLCOM_REFRESH           = 0x07
	MySQLCOM_SHUTDOWN          = 0x08
	MySQLCOM_STATISTICS        = 0x09
	MySQLCOM_PROCESS_INFO      = 0x0a
	MySQLCOM_CONNECT           = 0x0b
	MySQLCOM_PROCESS_KILL      = 0x0c
	MySQLCOM_DEBUG             = 0x0d
	MySQLCOM_PING              = 0x0e
	MySQLCOM_TIME              = 0x0f
	MySQLCOM_DELAYED_INSERT    = 0x10
	MySQLCOM_CHANGE_USER       = 0x11
	MySQLCOM_BINLOG_DUMP       = 0x12
	MySQLCOM_TABLE_DUMP        = 0x13
	MySQLCOM_CONNECT_OUT       = 0x14
	MySQLCOM_REGISTER_SLAVE    = 0x15
	MySQLCOM_STMT_PREPARE      = 0x16
	MySQLCOM_STMT_EXECUTE      = 0x17
	MySQLCOM_STMT_SEND_LONG_DATA = 0x18
	MySQLCOM_STMT_CLOSE        = 0x19
	MySQLCOM_STMT_RESET        = 0x1a
	MySQLCOM_SET_OPTION        = 0x1b
	MySQLCOM_STMT_FETCH        = 0x1c
	MySQLCOM_DAEMON            = 0x1d
	MySQLCOM_BINLOG_DUMP_GTID  = 0x1e
	MySQLCOM_RESET_CONNECTION  = 0x1f
)

const (
	MYSQL_TYPE_DECIMAL     = 0x00
	MYSQL_TYPE_TINY        = 0x01
	MYSQL_TYPE_SHORT       = 0x02
	MYSQL_TYPE_LONG        = 0x03
	MYSQL_TYPE_FLOAT       = 0x04
	MYSQL_TYPE_DOUBLE      = 0x05
	MYSQL_TYPE_NULL        = 0x06
	MYSQL_TYPE_TIMESTAMP   = 0x07
	MYSQL_TYPE_LONGLONG    = 0x08
	MYSQL_TYPE_INT24       = 0x09
	MYSQL_TYPE_DATE        = 0x0a
	MYSQL_TYPE_TIME        = 0x0b
	MYSQL_TYPE_DATETIME    = 0x0c
	MYSQL_TYPE_YEAR        = 0x0d
	MYSQL_TYPE_NEWDATE     = 0x0e
	MYSQL_TYPE_VARCHAR     = 0x0f
	MYSQL_TYPE_BIT         = 0x10
	MYSQL_TYPE_NEWDECIMAL  = 0xf6
	MYSQL_TYPE_ENUM        = 0xf7
	MYSQL_TYPE_SET         = 0xf8
	MYSQL_TYPE_TINY_BLOB   = 0xf9
	MYSQL_TYPE_MEDIUM_BLOB = 0xfa
	MYSQL_TYPE_LONG_BLOB   = 0xfb
	MYSQL_TYPE_BLOB        = 0xfc
	MYSQL_TYPE_VAR_STRING  = 0xfd
	MYSQL_TYPE_STRING      = 0xfe
	MYSQL_TYPE_GEOMETRY    = 0xff
)

type MySQLPacket struct {
	Length     uint32
	SequenceID uint8
	Command    uint8
	Payload    []byte
}

type MySQLStmtPrepareResponse struct {
	StatementID uint32
	NumColumns  uint16
	NumParams   uint16
	Warnings    uint16
}

type MySQLStmtExecuteRequest struct {
	StatementID uint32
	Flags       uint8
	Iteration   uint32
	NumParams   uint16
	NullBitmap  []byte
	ParamsBound []bool
	ParamTypes  []uint16
	ParamValues []interface{}
}

type PreparedStatement struct {
	ID         uint32
	SQL        string
	NumParams  int
	LastUsed   int64
}

func ParseMySQLPacket(data []byte) (*MySQLPacket, error) {
	if len(data) < 4 {
		return nil, errors.New("packet too short")
	}

	pkt := &MySQLPacket{}
	pkt.Length = uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16
	pkt.SequenceID = data[3]

	if len(data) < int(pkt.Length)+4 {
		return nil, errors.New("incomplete packet")
	}

	if pkt.Length > 0 {
		pkt.Command = data[4]
		pkt.Payload = data[5 : 4+pkt.Length]
	}

	return pkt, nil
}

func (p *MySQLPacket) GetQuery() string {
	if p.Command == MySQLCOM_QUERY && len(p.Payload) > 0 {
		return string(p.Payload)
	}
	return ""
}

func (p *MySQLPacket) GetPrepareQuery() string {
	if p.Command == MySQLCOM_STMT_PREPARE && len(p.Payload) > 0 {
		return string(p.Payload)
	}
	return ""
}

func ParseMySQLStmtPrepareResponse(data []byte) (*MySQLStmtPrepareResponse, error) {
	if len(data) < 12 {
		return nil, errors.New("prepare response too short")
	}

	if data[4] != 0x00 {
		return nil, errors.New("not a prepare OK response")
	}

	resp := &MySQLStmtPrepareResponse{}
	resp.StatementID = binary.LittleEndian.Uint32(data[5:9])
	resp.NumColumns = binary.LittleEndian.Uint16(data[9:11])
	resp.NumParams = binary.LittleEndian.Uint16(data[11:13])
	if len(data) >= 15 {
		resp.Warnings = binary.LittleEndian.Uint16(data[13:15])
	}

	return resp, nil
}

func ParseMySQLStmtExecuteRequest(data []byte, numParams int) (*MySQLStmtExecuteRequest, error) {
	if len(data) < 9 {
		return nil, errors.New("execute request too short")
	}

	pkt, err := ParseMySQLPacket(data)
	if err != nil {
		return nil, err
	}

	if pkt.Command != MySQLCOM_STMT_EXECUTE {
		return nil, errors.New("not an execute request")
	}

	exec := &MySQLStmtExecuteRequest{}
	exec.StatementID = binary.LittleEndian.Uint32(pkt.Payload[0:4])
	exec.Flags = pkt.Payload[4]
	exec.Iteration = binary.LittleEndian.Uint32(pkt.Payload[5:9])

	if numParams == 0 {
		return exec, nil
	}

	pos := 9
	nullBitmapLen := (numParams + 7) / 8
	if pos+nullBitmapLen > len(pkt.Payload) {
		return nil, errors.New("not enough data for null bitmap")
	}
	exec.NullBitmap = make([]byte, nullBitmapLen)
	copy(exec.NullBitmap, pkt.Payload[pos:pos+nullBitmapLen])
	pos += nullBitmapLen

	if pos >= len(pkt.Payload) {
		return nil, errors.New("no new-params-bound flag")
	}

	newParamsBound := pkt.Payload[pos]
	pos++

	exec.ParamsBound = make([]bool, numParams)
	exec.ParamTypes = make([]uint16, numParams)
	exec.ParamValues = make([]interface{}, numParams)

	if newParamsBound == 1 {
		typeDataLen := numParams * 2
		if pos+typeDataLen > len(pkt.Payload) {
			return nil, errors.New("not enough data for param types")
		}

		for i := 0; i < numParams; i++ {
			exec.ParamTypes[i] = binary.LittleEndian.Uint16(pkt.Payload[pos+i*2 : pos+i*2+2])
			exec.ParamsBound[i] = true
		}
		pos += typeDataLen

		for i := 0; i < numParams; i++ {
			if isNull(exec.NullBitmap, i) {
				exec.ParamValues[i] = nil
				continue
			}

			val, n, err := parseMySQLParam(pkt.Payload[pos:], exec.ParamTypes[i])
			if err != nil {
				exec.ParamValues[i] = "?"
				continue
			}
			exec.ParamValues[i] = val
			pos += n
		}
	}

	return exec, nil
}

func isNull(bitmap []byte, index int) bool {
	byteIdx := index / 8
	bitIdx := index % 8
	if byteIdx >= len(bitmap) {
		return false
	}
	return (bitmap[byteIdx] & (1 << uint(bitIdx))) != 0
}

func parseMySQLParam(data []byte, fieldType uint16) (interface{}, int, error) {
	switch fieldType & 0xff {
	case MYSQL_TYPE_NULL:
		return nil, 0, nil
	case MYSQL_TYPE_TINY:
		if len(data) < 1 {
			return nil, 0, errors.New("not enough data")
		}
		return int8(data[0]), 1, nil
	case MYSQL_TYPE_SHORT:
		if len(data) < 2 {
			return nil, 0, errors.New("not enough data")
		}
		return int16(binary.LittleEndian.Uint16(data[:2])), 2, nil
	case MYSQL_TYPE_LONG, MYSQL_TYPE_INT24:
		if len(data) < 4 {
			return nil, 0, errors.New("not enough data")
		}
		return int32(binary.LittleEndian.Uint32(data[:4])), 4, nil
	case MYSQL_TYPE_LONGLONG:
		if len(data) < 8 {
			return nil, 0, errors.New("not enough data")
		}
		return int64(binary.LittleEndian.Uint64(data[:8])), 8, nil
	case MYSQL_TYPE_FLOAT:
		if len(data) < 4 {
			return nil, 0, errors.New("not enough data")
		}
		bits := binary.LittleEndian.Uint32(data[:4])
		return float32(bits), 4, nil
	case MYSQL_TYPE_DOUBLE:
		if len(data) < 8 {
			return nil, 0, errors.New("not enough data")
		}
		bits := binary.LittleEndian.Uint64(data[:8])
		return float64(bits), 8, nil
	case MYSQL_TYPE_VARCHAR, MYSQL_TYPE_VAR_STRING, MYSQL_TYPE_STRING, MYSQL_TYPE_BLOB, MYSQL_TYPE_TINY_BLOB, MYSQL_TYPE_MEDIUM_BLOB, MYSQL_TYPE_LONG_BLOB:
		val, n, err := readLengthEncodedString(data)
		if err != nil {
			return nil, 0, err
		}
		return val, n, nil
	case MYSQL_TYPE_DECIMAL, MYSQL_TYPE_NEWDECIMAL:
		val, n, err := readLengthEncodedString(data)
		if err != nil {
			return nil, 0, err
		}
		return val, n, nil
	case MYSQL_TYPE_DATE, MYSQL_TYPE_DATETIME, MYSQL_TYPE_TIMESTAMP:
		if len(data) < 1 {
			return nil, 0, errors.New("not enough data")
		}
		length := int(data[0])
		if length == 0 {
			return "0000-00-00", 1, nil
		}
		if len(data) < length+1 {
			return nil, 0, errors.New("not enough data")
		}
		year := binary.LittleEndian.Uint16(data[1:3])
		month := data[3]
		day := data[4]
		dateStr := fmt.Sprintf("%04d-%02d-%02d", year, month, day)
		if length >= 7 {
			hour := data[5]
			minute := data[6]
			second := data[7]
			dateStr = fmt.Sprintf("%s %02d:%02d:%02d", dateStr, hour, minute, second)
		}
		return dateStr, length + 1, nil
	case MYSQL_TYPE_TIME:
		if len(data) < 1 {
			return nil, 0, errors.New("not enough data")
		}
		length := int(data[0])
		if length == 0 {
			return "00:00:00", 1, nil
		}
		if len(data) < length+1 {
			return nil, 0, errors.New("not enough data")
		}
		negative := data[1]
		hours := binary.LittleEndian.Uint32(data[2:6])
		minutes := data[6]
		seconds := data[7]
		sign := ""
		if negative != 0 {
			sign = "-"
		}
		return fmt.Sprintf("%s%02d:%02d:%02d", sign, hours, minutes, seconds), length + 1, nil
	default:
		return fmt.Sprintf("?[type=%d]", fieldType&0xff), 0, nil
	}
}

func readLengthEncodedString(data []byte) (string, int, error) {
	if len(data) == 0 {
		return "", 0, errors.New("empty data")
	}

	length, n, _ := readLengthEncodedInteger(data, 0)
	if length == 0 || length == 0xfb {
		return "", n, nil
	}

	if len(data) < n+int(length) {
		return string(data[n:]), len(data) - n, nil
	}

	return string(data[n : n+int(length)]), n + int(length), nil
}

func readLengthEncodedInteger(data []byte, pos int) (uint64, int, int) {
	if pos >= len(data) {
		return 0, 0, pos
	}

	switch data[pos] {
	case 0xfb:
		return 0, 1, pos + 1
	case 0xfc:
		if pos+2 >= len(data) {
			return 0, 0, pos
		}
		return uint64(binary.LittleEndian.Uint16(data[pos+1 : pos+3])), 2, pos + 3
	case 0xfd:
		if pos+3 >= len(data) {
			return 0, 0, pos
		}
		return uint64(data[pos+1]) | uint64(data[pos+2])<<8 | uint64(data[pos+3])<<16, 3, pos + 4
	case 0xfe:
		if pos+8 >= len(data) {
			return 0, 0, pos
		}
		return binary.LittleEndian.Uint64(data[pos+1 : pos+9]), 8, pos + 9
	default:
		return uint64(data[pos]), 1, pos + 1
	}
}

func ReplaceParams(sql string, params []interface{}) string {
	result := sql
	paramIndex := 0

	for i := 0; i < len(result) && paramIndex < len(params); i++ {
		if result[i] == '?' {
			paramStr := formatParam(params[paramIndex])
			result = result[:i] + paramStr + result[i+1:]
			i += len(paramStr) - 1
			paramIndex++
		}
	}

	return result
}

func formatParam(param interface{}) string {
	if param == nil {
		return "NULL"
	}

	switch v := param.(type) {
	case string:
		return "'" + escapeString(v) + "'"
	case []byte:
		return "'" + escapeString(string(v)) + "'"
	case int8, int16, int32, int64, int, uint8, uint16, uint32, uint64, uint:
		return fmt.Sprintf("%d", v)
	case float32, float64:
		return fmt.Sprintf("%f", v)
	case bool:
		if v {
			return "TRUE"
		}
		return "FALSE"
	default:
		return "?"
	}
}

func escapeString(s string) string {
	s = strings.ReplaceAll(s, "'", "''")
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\t", "\\t")
	return s
}

func (p *MySQLPacket) GetCommandName() string {
	switch p.Command {
	case MySQLCOM_QUIT:
		return "QUIT"
	case MySQLCOM_INIT_DB:
		return "INIT_DB"
	case MySQLCOM_QUERY:
		return "QUERY"
	case MySQLCOM_FIELD_LIST:
		return "FIELD_LIST"
	case MySQLCOM_CREATE_DB:
		return "CREATE_DB"
	case MySQLCOM_DROP_DB:
		return "DROP_DB"
	case MySQLCOM_REFRESH:
		return "REFRESH"
	case MySQLCOM_SHUTDOWN:
		return "SHUTDOWN"
	case MySQLCOM_STATISTICS:
		return "STATISTICS"
	case MySQLCOM_PROCESS_INFO:
		return "PROCESS_INFO"
	case MySQLCOM_PING:
		return "PING"
	case MySQLCOM_STMT_PREPARE:
		return "STMT_PREPARE"
	case MySQLCOM_STMT_EXECUTE:
		return "STMT_EXECUTE"
	case MySQLCOM_STMT_CLOSE:
		return "STMT_CLOSE"
	case MySQLCOM_STMT_RESET:
		return "STMT_RESET"
	case MySQLCOM_STMT_FETCH:
		return "STMT_FETCH"
	case MySQLCOM_CHANGE_USER:
		return "CHANGE_USER"
	default:
		return fmt.Sprintf("UNKNOWN(0x%02x)", p.Command)
	}
}

func ParseMySQLOKPacket(data []byte) (affectedRows, lastInsertID uint64, err error) {
	if len(data) < 7 {
		return 0, 0, errors.New("OK packet too short")
	}

	if data[4] != 0x00 && data[4] != 0xfe {
		return 0, 0, errors.New("not an OK packet")
	}

	pos := 5
	affectedRows, _, pos = readLengthEncodedInteger(data, pos)
	lastInsertID, _, _ = readLengthEncodedInteger(data, pos)

	return affectedRows, lastInsertID, nil
}

func IsMySQLQuery(payload string) bool {
	upper := strings.ToUpper(strings.TrimSpace(payload))
	if len(upper) == 0 {
		return false
	}

	keywords := []string{"SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "ALTER", "TRUNCATE", "REPLACE", "MERGE", "CALL", "EXPLAIN", "SHOW", "SET", "GRANT", "REVOKE", "USE", "BEGIN", "COMMIT", "ROLLBACK", "SAVEPOINT", "RELEASE", "LOCK", "UNLOCK", "PREPARE", "EXECUTE", "DEALLOCATE"}
	for _, kw := range keywords {
		if strings.HasPrefix(upper, kw) {
			return true
		}
	}
	return false
}

func ExtractQueryType(sql string) string {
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
