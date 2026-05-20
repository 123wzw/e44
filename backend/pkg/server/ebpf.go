package server

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/ringbuf"
	"db-audit/pkg/protocol"
)

//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -cc clang -cflags "-O2 -g -Wall -Werror" bpf ../ebpf/audit.bpf.c

type BPFEvent struct {
	Timestamp   uint64
	Duration    uint64
	StmtID      uint64
	Pid         uint32
	Tid         uint32
	Uid         uint32
	Gid         uint32
	ConnID      uint32
	Sport       uint16
	Dport       uint16
	Saddr       uint32
	Daddr       uint32
	Protocol    uint8
	Direction   uint8
	EventType   uint8
	PayloadType uint8
	PayloadLen  uint16
	StmtLen     uint16
	Payload     [4096]byte
	Comm        [64]byte
	Stmt        [2048]byte
}

const (
	EventTypeQuery     = 1
	EventTypeResponse = 2
	EventTypeStmtPrep = 3
	EventTypeStmtExec = 4
	EventTypeParams   = 5

	PayloadTypeRaw    = 0
	PayloadTypeMySQL = 1
	PayloadTypePG    = 2
)

type PreparedStmt struct {
	ID        uint64
	ConnID    uint32
	SQL       string
	NumParams int
	ParamTypes []uint32
	LastUsed  int64
}

type PendingQuery struct {
	StmtID    uint64
	SQL       string
	Params    []interface{}
	Timestamp uint64
}

type BPFManager struct {
	objs        *bpfObjects
	ringbuf     *ringbuf.Reader
	eventChan   chan *SQLEvent
	store       *EventStore
	quit        chan struct{}

	mu          sync.Mutex
	mysqlStmts   map[uint64]*PreparedStmt
	pgStmts      map[string]*PreparedStmt
	pending       map[string]*PendingQuery
	pendingByConn   map[uint32]*PendingQuery
}

func NewBPFManager(store *EventStore) (*BPFManager, error) {
	objs := bpfObjects{}
	spec, err := loadBpf()
	if err != nil {
		return nil, fmt.Errorf("loading bpf: %w", err)
	}

	if err := spec.LoadAndAssign(&objs, nil); err != nil {
		return nil, fmt.Errorf("loading and assigning: %w", err)
	}

	rb, err := ringbuf.NewReader(objs.Events)
	if err != nil {
		objs.Close()
		return nil, fmt.Errorf("creating ringbuf reader: %w", err)
	}

	return &BPFManager{
		objs:          &objs,
		ringbuf:         rb,
		eventChan:       make(chan *SQLEvent, 10000),
		store:           store,
		quit:            make(chan struct{}),
		mysqlStmts:      make(map[uint64]*PreparedStmt),
		pgStmts:         make(map[string]*PreparedStmt),
		pending:          make(map[string]*PendingQuery),
		pendingByConn:    make(map[uint32]*PendingQuery),
	}, nil
}

func (m *BPFManager) Start() {
	go m.readEvents()
	go m.processEvents()
	go m.cleanupStaleEntries()
}

func (m *BPFManager) Stop() {
	close(m.quit)
	m.ringbuf.Close()
	m.objs.Close()
}

func (m *BPFManager) EventChan() <-chan *SQLEvent {
	return m.eventChan
}

func (m *BPFManager) readEvents() {
	for {
		select {
		case <-m.quit:
			return
		default:
			record, err := m.ringbuf.Read()
			if err != nil {
				if err == ringbuf.ErrClosed {
					return
				}
				log.Printf("ringbuf read error: %v", err)
				continue
			}

			var event BPFEvent
			if err := binary.Read(bytes.NewReader(record.RawSample), binary.LittleEndian, &event); err != nil {
				log.Printf("failed to decode event: %v", err)
				continue
			}

			m.handleEvent(&event)
		}
	}
}

func (m *BPFManager) handleEvent(evt *BPFEvent) {
	payload := evt.Payload[:evt.PayloadLen]
	stmt := ""
	if evt.StmtLen > 0 {
		stmt = string(evt.Stmt[:evt.StmtLen])
	}

	dbType := m.detectDatabaseType(evt.Dport, payload, evt.PayloadType)
	if dbType == "" {
		return
	}

	key := fmt.Sprintf("%d-%d", evt.Pid, evt.Tid)

	if evt.Direction == 1 {
		switch evt.EventType {
		case EventTypeStmtPrep:
			m.handleStmtPrepare(evt, dbType, stmt, payload)
		case EventTypeStmtExec:
			m.handleStmtExecute(evt, dbType, stmt, payload, key)
		case EventTypeQuery:
			m.handleQuery(evt, dbType, stmt, payload, key)
		}
	} else {
		m.handleResponse(evt, dbType, payload, key)
	}
}

func (m *BPFManager) handleStmtPrepare(evt *BPFEvent, dbType, stmt string, payload []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if dbType == "mysql" {
		pkt, err := protocol.ParseMySQLPacket(payload)
		if err != nil {
			return
		}

		if pkt.Command == protocol.MySQLCOM_STMT_PREPARE {
			sql := pkt.GetPrepareQuery()
			if sql != "" {
				stmtID := evt.StmtID
				if stmtID == 0 {
					stmtID = uint64(evt.ConnID)<<32 | uint64(time.Now().UnixNano()&0xFFFFFFFF)
				}
				m.mysqlStmts[stmtID] = &PreparedStmt{
					ID:       stmtID,
					ConnID:     evt.ConnID,
					SQL:        sql,
					LastUsed:   time.Now().UnixNano(),
				}
			}
		}
	} else if dbType == "postgresql" {
		parse, err := protocol.ParsePGParseMessage(payload)
		if err != nil {
			return
		}

		if parse.Query != "" {
			stmtKey := fmt.Sprintf("%d-%s", evt.ConnID, parse.StatementName)
			m.pgStmts[stmtKey] = &PreparedStmt{
				ID:       uint64(evt.ConnID),
				ConnID:     evt.ConnID,
				SQL:        parse.Query,
				NumParams:  int(parse.NumParams),
				ParamTypes: parse.ParamTypes,
				LastUsed:  time.Now().UnixNano(),
			}
		}
	}
}

func (m *BPFManager) handleStmtExecute(evt *BPFEvent, dbType, stmt string, payload []byte, key string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var sql string
	var params []interface{}

	if dbType == "mysql" {
		sql, params = m.resolveMySQLStmt(evt, payload)
	} else if dbType == "postgresql" {
		sql, params = m.resolvePGStmt(evt, payload)
	}

	if sql != "" {
		m.pending[key] = &PendingQuery{
			StmtID:    evt.StmtID,
			SQL:       sql,
			Params:    params,
			Timestamp: evt.Timestamp,
		}
	}
}

func (m *BPFManager) handleQuery(evt *BPFEvent, dbType, stmt string, payload []byte, key string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var sql string
	var queryType string

	if dbType == "mysql" {
		pkt, err := protocol.ParseMySQLPacket(payload)
		if err == nil {
			sql = pkt.GetQuery()
			queryType = pkt.GetCommandName()
		}
	} else if dbType == "postgresql" {
		msg, err := protocol.ParsePGMessage(payload)
		if err == nil {
			sql = msg.GetQuery()
			queryType = msg.GetCommandName()
		}
	}

	if sql == "" {
		sql = stmt
	}

	if sql == "" {
		return
	}

	if queryType == "" {
		queryType = protocol.ExtractQueryType(sql)
	}

	m.pending[key] = &PendingQuery{
		SQL:       sql,
		Timestamp: evt.Timestamp,
	}
}

func (m *BPFManager) handleResponse(evt *BPFEvent, dbType string, payload []byte, key string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	pending, ok := m.pending[key]
	if !ok {
		return
	}
	delete(m.pending, key)

	sqlEvent := &SQLEvent{
		Timestamp:    time.Unix(0, int64(evt.Timestamp)),
		DatabaseType: dbType,
		SQL:          pending.SQL,
		QueryType:    protocol.ExtractQueryType(pending.SQL),
		Duration:     int64(evt.Duration),
		ClientIP:     intToIP(evt.Saddr).String(),
		ClientPort:   evt.Sport,
		ServerIP:     intToIP(evt.Daddr).String(),
		ServerPort:   evt.Dport,
		PID:          evt.Pid,
		TID:          evt.Tid,
		Comm:         nullTerminatedString(evt.Comm[:]),
		Status:       "success",
	}

	if dbType == "mysql" {
		if rows, _, err := protocol.ParseMySQLOKPacket(payload); err == nil {
			sqlEvent.RowsAffected = rows
		}
	} else if dbType == "postgresql" {
		if _, rows, err := protocol.ParsePGCommandComplete(payload); err == nil {
			sqlEvent.RowsReturned = rows
		}
	}

	m.eventChan <- sqlEvent
}

func (m *BPFManager) resolveMySQLStmt(evt *BPFEvent, payload []byte) (string, []interface{}) {
	pkt, err := protocol.ParseMySQLPacket(payload)
	if err != nil {
		return "", nil
	}

	if pkt.Command != protocol.MySQLCOM_STMT_EXECUTE {
		return "", nil
	}

	stmtID := evt.StmtID
	stmt, ok := m.mysqlStmts[stmtID]
	if !ok {
		for _, s := range m.mysqlStmts {
			if s.ConnID == evt.ConnID {
				stmt = s
				break
			}
		}
	}

	if stmt == nil {
		return "", nil
	}

	stmt.LastUsed = time.Now().UnixNano()

	exec, err := protocol.ParseMySQLStmtExecuteRequest(payload, stmt.NumParams)
	if err != nil {
		return stmt.SQL, nil
	}

	if len(exec.ParamValues) > 0 {
		return protocol.ReplaceParams(stmt.SQL, exec.ParamValues), exec.ParamValues
	}

	return stmt.SQL, nil
}

func (m *BPFManager) resolvePGStmt(evt *BPFEvent, payload []byte) (string, []interface{}) {
	bind, err := protocol.ParsePGBindMessage(payload)
	if err != nil {
		return "", nil
	}

	stmtKey := fmt.Sprintf("%d-%s", evt.ConnID, bind.StatementName)
	stmt, ok := m.pgStmts[stmtKey]
	if !ok {
		for _, s := range m.pgStmts {
			if s.ConnID == evt.ConnID && (bind.StatementName == "" || strings.HasPrefix(s.SQL, "SELECT")) {
				stmt = s
				break
			}
		}
	}

	if stmt == nil {
		return "", nil
	}

	stmt.LastUsed = time.Now().UnixNano()

	if bind.ParamValues != nil && len(bind.ParamValues) > 0 {
		params := make([]interface{}, len(bind.ParamValues))
		for i, p := range bind.ParamValues {
			params[i] = p.AsString()
		}
		return protocol.ReplacePGParams(stmt.SQL, bind.ParamValues, stmt.ParamTypes), params
	}

	return stmt.SQL, nil
}

func (m *BPFManager) detectDatabaseType(port uint16, payload []byte, payloadType uint8) string {
	switch port {
	case 3306:
		return "mysql"
	case 5432, 5433:
		return "postgresql"
	}

	if payloadType == PayloadTypeMySQL {
		return "mysql"
	} else if payloadType == PayloadTypePG {
		return "postgresql"
	}

	if len(payload) > 4 {
		if protocol.IsMySQLQuery(string(payload[4:])) {
			return "mysql"
		}
		if len(payload) > 5 && protocol.IsPGQuery(string(payload[5:])) {
			return "postgresql"
		}
	}

	return ""
}

func (m *BPFManager) processEvents() {
	for event := range m.eventChan {
		event.ID = generateID()
		m.store.Add(event)
	}
}

func (m *BPFManager) cleanupStaleEntries() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-m.quit:
			return
		case <-ticker.C:
			m.cleanup()
		}
	}
}

func (m *BPFManager) cleanup() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UnixNano()
	ttl := int64(30 * time.Minute)

	for id, stmt := range m.mysqlStmts {
		if now-stmt.LastUsed > ttl {
			delete(m.mysqlStmts, id)
		}
	}

	for key, stmt := range m.pgStmts {
		if now-stmt.LastUsed > ttl {
			delete(m.pgStmts, key)
		}
	}

	for key, pending := range m.pending {
		if now-int64(pending.Timestamp) > int64(5*time.Minute) {
			delete(m.pending, key)
		}
	}

	log.Printf("cleanup complete: mysql stmts=%d, pg stmts=%d, pending=%d",
		len(m.mysqlStmts), len(m.pgStmts), len(m.pending))
}

func intToIP(ip uint32) net.IP {
	return net.IPv4(
		byte(ip),
		byte(ip>>8),
		byte(ip>>16),
		byte(ip>>24),
	)
}

func nullTerminatedString(b []byte) string {
	if n := bytes.IndexByte(b, 0); n >= 0 {
		return string(b[:n])
	}
	return string(b)
}

func generateID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
