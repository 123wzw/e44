package server

import (
	"fmt"
	"regexp"
	"sync"
	"time"
)

type AlertRule struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Pattern     string    `json:"pattern"`
	Regex       *regexp.Regexp `json:"-"`
	Severity    string    `json:"severity"` // low, medium, high, critical
	Action      string    `json:"action"`   // alert, block
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type SecurityAlert struct {
	ID          string    `json:"id"`
	Timestamp   time.Time `json:"timestamp"`
	RuleID      string    `json:"rule_id"`
	RuleName    string    `json:"rule_name"`
	Severity    string    `json:"severity"`
	Action      string    `json:"action"`
	SQL         string    `json:"sql"`
	MatchedText string    `json:"matched_text"`
	DatabaseType string   `json:"database_type"`
	Database    string    `json:"database"`
	User        string    `json:"user"`
	ClientIP    string    `json:"client_ip"`
	ClientPort  uint16    `json:"client_port"`
	ServerIP    string    `json:"server_ip"`
	ServerPort  uint16    `json:"server_port"`
	PID         uint32    `json:"pid"`
	Comm        string    `json:"comm"`
	Blocked     bool      `json:"blocked"`
}

type SQLEvent struct {
	ID           string    `json:"id"`
	Timestamp    time.Time `json:"timestamp"`
	DatabaseType string    `json:"database_type"`
	Database     string    `json:"database"`
	User         string    `json:"user"`
	SQL          string    `json:"sql"`
	QueryType    string    `json:"query_type"`
	Duration     int64     `json:"duration_ns"`
	RowsAffected uint64    `json:"rows_affected"`
	RowsReturned uint64    `json:"rows_returned"`
	ClientIP     string    `json:"client_ip"`
	ClientPort   uint16    `json:"client_port"`
	ServerIP     string    `json:"server_ip"`
	ServerPort   uint16    `json:"server_port"`
	PID          uint32    `json:"pid"`
	TID          uint32    `json:"tid"`
	Comm         string    `json:"comm"`
	Status       string    `json:"status"`
	ErrorMessage string    `json:"error_message,omitempty"`
}

type QueryStats struct {
	Query          string        `json:"query"`
	QueryType      string        `json:"query_type"`
	Count          int64         `json:"count"`
	TotalDuration  int64         `json:"total_duration_ns"`
	MinDuration    int64         `json:"min_duration_ns"`
	MaxDuration    int64         `json:"max_duration_ns"`
	AvgDuration    int64         `json:"avg_duration_ns"`
	TotalRows      uint64        `json:"total_rows"`
	LastExecuted   time.Time     `json:"last_executed"`
}

type SlowQuery struct {
	SQLEvent
	Threshold int64 `json:"threshold_ns"`
}

type EventStore struct {
	mu           sync.RWMutex
	events       []*SQLEvent
	maxEvents    int
	queryStats   map[string]*QueryStats
	slowQueries  []*SlowQuery
	slowThreshold int64
	totalQueries int64
	totalErrors  int64

	alertRules   map[string]*AlertRule
	alerts       []*SecurityAlert
	maxAlerts    int
	totalAlerts  int64
	blockedCount int64
}

func NewEventStore(maxEvents int, slowThreshold int64) *EventStore {
	store := &EventStore{
		events:        make([]*SQLEvent, 0, maxEvents),
		maxEvents:     maxEvents,
		queryStats:    make(map[string]*QueryStats),
		slowQueries:   make([]*SlowQuery, 0, 1000),
		slowThreshold: slowThreshold,
		alertRules:    make(map[string]*AlertRule),
		alerts:        make([]*SecurityAlert, 0, 1000),
		maxAlerts:     1000,
	}
	store.initDefaultRules()
	return store
}

func (s *EventStore) Add(event *SQLEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.events = append(s.events, event)
	if len(s.events) > s.maxEvents {
		s.events = s.events[len(s.events)-s.maxEvents:]
	}

	s.totalQueries++
	if event.Status == "error" {
		s.totalErrors++
	}

	queryKey := normalizeQuery(event.SQL)
	if stats, ok := s.queryStats[queryKey]; ok {
		stats.Count++
		stats.TotalDuration += event.Duration
		if event.Duration < stats.MinDuration {
			stats.MinDuration = event.Duration
		}
		if event.Duration > stats.MaxDuration {
			stats.MaxDuration = event.Duration
		}
		stats.AvgDuration = stats.TotalDuration / stats.Count
		stats.TotalRows += event.RowsReturned + event.RowsAffected
		stats.LastExecuted = event.Timestamp
	} else {
		s.queryStats[queryKey] = &QueryStats{
			Query:         event.SQL,
			QueryType:     event.QueryType,
			Count:         1,
			TotalDuration: event.Duration,
			MinDuration:   event.Duration,
			MaxDuration:   event.Duration,
			AvgDuration:   event.Duration,
			TotalRows:     event.RowsReturned + event.RowsAffected,
			LastExecuted:  event.Timestamp,
		}
	}

	if event.Duration >= s.slowThreshold {
		s.slowQueries = append(s.slowQueries, &SlowQuery{
			SQLEvent:  *event,
			Threshold: s.slowThreshold,
		})
		if len(s.slowQueries) > 1000 {
			s.slowQueries = s.slowQueries[len(s.slowQueries)-1000:]
		}
	}
}

func (s *EventStore) GetEvents(limit int) []*SQLEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 || limit > len(s.events) {
		limit = len(s.events)
	}
	start := len(s.events) - limit
	result := make([]*SQLEvent, limit)
	copy(result, s.events[start:])
	return result
}

func (s *EventStore) GetQueryStats(limit int) []*QueryStats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := make([]*QueryStats, 0, len(s.queryStats))
	for _, s := range s.queryStats {
		stats = append(stats, s)
	}

	if limit > 0 && limit < len(stats) {
		stats = stats[:limit]
	}
	return stats
}

func (s *EventStore) GetSlowQueries(limit int) []*SlowQuery {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 || limit > len(s.slowQueries) {
		limit = len(s.slowQueries)
	}
	start := len(s.slowQueries) - limit
	result := make([]*SlowQuery, limit)
	copy(result, s.slowQueries[start:])
	return result
}

func (s *EventStore) GetStats() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return map[string]interface{}{
		"total_queries":   s.totalQueries,
		"total_errors":    s.totalErrors,
		"unique_queries":  len(s.queryStats),
		"slow_queries":    len(s.slowQueries),
		"slow_threshold":  s.slowThreshold,
	}
}

func normalizeQuery(query string) string {
	if len(query) > 200 {
		return query[:200]
	}
	return query
}

func (s *EventStore) initDefaultRules() {
	defaultRules := []*AlertRule{
		{
			ID:          "rule-001",
			Name:        "查询密码字段",
			Description: "检测对密码、密钥等敏感字段的查询",
			Pattern:     `(?i)(password|passwd|pwd|secret|token|api_key|private_key)\s*[=,]`,
			Severity:    "high",
			Action:      "alert",
			Enabled:     true,
		},
		{
			ID:          "rule-002",
			Name:        "查询用户表",
			Description: "检测对用户表的全表扫描或敏感查询",
			Pattern:     `(?i)SELECT\s+.*\s+FROM\s+(users|user_accounts|customers)\b`,
			Severity:    "medium",
			Action:      "alert",
			Enabled:     true,
		},
		{
			ID:          "rule-003",
			Name:        "删除用户数据",
			Description: "检测删除用户表数据的操作",
			Pattern:     `(?i)DELETE\s+FROM\s+(users|user_accounts|customers)\b`,
			Severity:    "critical",
			Action:      "block",
			Enabled:     true,
		},
		{
			ID:          "rule-004",
			Name:        "SQL 注入特征",
			Description: "检测常见 SQL 注入特征",
			Pattern:     `(?i)('|")\s*OR\s+('|").*=.*('|")|UNION\s+SELECT|DROP\s+TABLE|--\s|;--`,
			Severity:    "critical",
			Action:      "block",
			Enabled:     true,
		},
		{
			ID:          "rule-005",
			Name:        "导出敏感数据",
			Description: "检测大量导出敏感数据的查询",
			Pattern:     `(?i)SELECT\s+.*\s+FROM\s+(users|credit_cards|bank_accounts)\s+LIMIT\s+\d{4,}`,
			Severity:    "high",
			Action:      "alert",
			Enabled:     true,
		},
		{
			ID:          "rule-006",
			Name:        "修改系统配置",
			Description: "检测修改系统配置的操作",
			Pattern:     `(?i)(ALTER|UPDATE)\s+(system_config|settings|global_variables)\b`,
			Severity:    "high",
			Action:      "block",
			Enabled:     true,
		},
	}

	for _, rule := range defaultRules {
		rule.CreatedAt = time.Now()
		rule.UpdatedAt = time.Now()
		if regex, err := regexp.Compile(rule.Pattern); err == nil {
			rule.Regex = regex
			s.alertRules[rule.ID] = rule
		}
	}
}

func (s *EventStore) AddAlertRule(rule *AlertRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	regex, err := regexp.Compile(rule.Pattern)
	if err != nil {
		return err
	}

	rule.ID = generateRuleID()
	rule.Regex = regex
	rule.CreatedAt = time.Now()
	rule.UpdatedAt = time.Now()
	s.alertRules[rule.ID] = rule
	return nil
}

func (s *EventStore) UpdateAlertRule(id string, rule *AlertRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, ok := s.alertRules[id]
	if !ok {
		return fmt.Errorf("rule not found")
	}

	regex, err := regexp.Compile(rule.Pattern)
	if err != nil {
		return err
	}

	existing.Name = rule.Name
	existing.Description = rule.Description
	existing.Pattern = rule.Pattern
	existing.Regex = regex
	existing.Severity = rule.Severity
	existing.Action = rule.Action
	existing.Enabled = rule.Enabled
	existing.UpdatedAt = time.Now()
	return nil
}

func (s *EventStore) DeleteAlertRule(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.alertRules, id)
}

func (s *EventStore) GetAlertRules() []*AlertRule {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rules := make([]*AlertRule, 0, len(s.alertRules))
	for _, rule := range s.alertRules {
		rules = append(rules, rule)
	}
	return rules
}

func (s *EventStore) CheckSQLForAlerts(event *SQLEvent) *SecurityAlert {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, rule := range s.alertRules {
		if !rule.Enabled {
			continue
		}

		if match := rule.Regex.FindString(event.SQL); match != "" {
			alert := &SecurityAlert{
				ID:           generateID(),
				Timestamp:    time.Now(),
				RuleID:       rule.ID,
				RuleName:     rule.Name,
				Severity:     rule.Severity,
				Action:       rule.Action,
				SQL:          event.SQL,
				MatchedText:  match,
				DatabaseType: event.DatabaseType,
				Database:     event.Database,
				User:         event.User,
				ClientIP:     event.ClientIP,
				ClientPort:   event.ClientPort,
				ServerIP:     event.ServerIP,
				ServerPort:   event.ServerPort,
				PID:          event.PID,
				Comm:         event.Comm,
				Blocked:      rule.Action == "block",
			}
			return alert
		}
	}
	return nil
}

func (s *EventStore) AddAlert(alert *SecurityAlert) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.alerts = append(s.alerts, alert)
	if len(s.alerts) > s.maxAlerts {
		s.alerts = s.alerts[len(s.alerts)-s.maxAlerts:]
	}
	s.totalAlerts++
	if alert.Blocked {
		s.blockedCount++
	}
}

func (s *EventStore) GetAlerts(limit int) []*SecurityAlert {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 || limit > len(s.alerts) {
		limit = len(s.alerts)
	}
	start := len(s.alerts) - limit
	result := make([]*SecurityAlert, limit)
	copy(result, s.alerts[start:])
	return result
}

func (s *EventStore) GetSecurityStats() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()

	severityCount := map[string]int64{
		"low":      0,
		"medium":   0,
		"high":     0,
		"critical": 0,
	}
	for _, alert := range s.alerts {
		severityCount[alert.Severity]++
	}

	return map[string]interface{}{
		"total_alerts":   s.totalAlerts,
		"blocked_count":  s.blockedCount,
		"active_rules":   len(s.alertRules),
		"severity_count": severityCount,
	}
}

func generateRuleID() string {
	return fmt.Sprintf("rule-%d", time.Now().UnixNano())
}
