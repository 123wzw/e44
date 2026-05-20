package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand"
	"time"

	"db-audit/pkg/protocol"
	"db-audit/pkg/server"
)

func main() {
	mode := flag.String("mode", "simulate", "Operation mode: ebpf or simulate")
	addr := flag.String("addr", ":8080", "HTTP server address")
	maxEvents := flag.Int("max-events", 10000, "Maximum events to store")
	slowThreshold := flag.Int64("slow-threshold", 1000000, "Slow query threshold in nanoseconds (default 1ms)")
	flag.Parse()

	store := server.NewEventStore(*maxEvents, *slowThreshold)
	var bpf *server.BPFManager
	var err error

	if *mode == "ebpf" {
		bpf, err = server.NewBPFManager(store)
		if err != nil {
			log.Fatalf("Failed to initialize BPF: %v", err)
		}
		bpf.Start()
		defer bpf.Stop()
		log.Println("eBPF mode started, capturing database traffic...")
	} else {
		log.Println("Simulate mode started, generating mock SQL events...")
		log.Println("Demonstrating Prepared Statements parameter reconstruction...")
		go simulateTraffic(store)
	}

	httpServer := server.NewHTTPServer(store, bpf)
	log.Printf("HTTP server starting on %s", *addr)
	if err := httpServer.Start(*addr); err != nil {
		log.Fatalf("HTTP server error: %v", err)
	}
}

func simulateTraffic(store *server.EventStore) {
	sampleQueries := []struct {
		sql         string
		queryType   string
		minDur      int64
		maxDur      int64
		rows        uint64
		isPrepared  bool
		params      []interface{}
	}{
		{"SELECT * FROM users WHERE id = ?", "SELECT", 100000, 500000, 1, true, nil},
		{"SELECT COUNT(*) FROM orders WHERE status = ? AND user_id = ?", "SELECT", 200000, 1000000, 1, true, nil},
		{"INSERT INTO users (name, email, created_at) VALUES (?, ?, NOW())", "INSERT", 500000, 2000000, 1, true, nil},
		{"UPDATE products SET price = ?, updated_at = NOW() WHERE id = ?", "UPDATE", 300000, 1500000, 1, true, nil},
		{"DELETE FROM sessions WHERE expires_at < NOW() AND user_id = ?", "DELETE", 1000000, 5000000, 100, true, nil},
		{"SELECT * FROM large_table WHERE created_at > DATE_SUB(NOW(), INTERVAL ? DAY)", "SELECT", 5000000, 20000000, 10000, true, nil},
		{"SELECT * FROM orders WHERE id IN (?, ?, ?, ?, ?)", "SELECT", 300000, 1500000, 5, true, nil},
		{"INSERT INTO orders (user_id, product_id, quantity, status) VALUES (?, ?, ?, ?)", "INSERT", 500000, 2000000, 1, true, nil},
		{"UPDATE users SET last_login = NOW(), login_count = login_count + 1 WHERE id = ?", "UPDATE", 200000, 1000000, 1, true, nil},
		{"SELECT name, email FROM users WHERE id = ?", "SELECT", 100000, 500000, 1, true, nil},
		{"SELECT username, password FROM users WHERE id = ?", "SELECT", 100000, 500000, 1, true, nil},
		{"SELECT * FROM users WHERE email = ? AND password = ?", "SELECT", 100000, 500000, 1, true, nil},
		{"EXPLAIN SELECT * FROM users JOIN orders ON users.id = orders.user_id", "EXPLAIN", 50000, 200000, 5, false, nil},
		{"SHOW TABLES", "SHOW", 10000, 50000, 50, false, nil},
		{"BEGIN", "BEGIN", 10000, 30000, 0, false, nil},
		{"COMMIT", "COMMIT", 10000, 50000, 0, false, nil},
		{"CREATE INDEX idx_orders_user_id ON orders(user_id)", "CREATE", 1000000, 10000000, 0, false, nil},
		{"SELECT pg_sleep(2)", "SELECT", 2000000000, 2000000000, 1, false, nil},
		{"DELETE FROM users WHERE id = ?", "DELETE", 1000000, 5000000, 1, true, nil},
		{"SELECT * FROM users LIMIT 5000", "SELECT", 5000000, 20000000, 5000, false, nil},
	}

	names := []string{"Alice", "Bob", "Charlie", "David", "Eva", "Frank", "Grace", "Henry", "Ivy", "Jack"}
	emails := []string{"alice@example.com", "bob@example.com", "charlie@example.com", "david@example.com", "eva@example.com"}
	statuses := []string{"pending", "shipped", "delivered", "cancelled", "refunded"}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		q := sampleQueries[rand.Intn(len(sampleQueries))]
		duration := q.minDur + rand.Int63n(q.maxDur-q.minDur)
		rows := q.rows
		if q.rows > 1 {
			rows = uint64(rand.Intn(int(q.rows)))
		}

		sql := q.sql
		queryType := q.queryType

		if q.isPrepared {
			paramCount := countPlaceholders(sql)
			params := generateRandomParams(paramCount, names, emails, statuses)
			sql = protocol.ReplaceParams(sql, params)
		}

		event := &server.SQLEvent{
			Timestamp:    time.Now(),
			DatabaseType: []string{"mysql", "postgresql"}[rand.Intn(2)],
			Database:     []string{"app_db", "analytics", "users"}[rand.Intn(3)],
			User:         []string{"app_user", "admin", "readonly"}[rand.Intn(3)],
			SQL:          sql,
			QueryType:    queryType,
			Duration:     duration,
			RowsAffected: rows,
			RowsReturned: rows,
			ClientIP:     fmt.Sprintf("192.168.1.%d", 100+rand.Intn(50)),
			ClientPort:   uint16(10000 + rand.Intn(50000)),
			ServerIP:     fmt.Sprintf("10.0.0.%d", 10+rand.Intn(10)),
			ServerPort:   uint16([]int{3306, 5432}[rand.Intn(2)]),
			PID:          uint32(1000 + rand.Intn(9000)),
			TID:          uint32(10000 + rand.Intn(90000)),
			Comm:         []string{"mysqld", "postgres", "node", "python3", "java"}[rand.Intn(5)],
			Status:       "success",
		}

		if rand.Float64() < 0.02 {
			event.Status = "error"
			event.ErrorMessage = "Query syntax error"
		}

		store.Add(event)
	}
}

func countPlaceholders(sql string) int {
	count := 0
	for _, c := range sql {
		if c == '?' {
			count++
		}
	}
	return count
}

func generateRandomParams(count int, names, emails, statuses []string) []interface{} {
	params := make([]interface{}, count)
	for i := 0; i < count; i++ {
		switch rand.Intn(4) {
		case 0:
			params[i] = names[rand.Intn(len(names))]
		case 1:
			params[i] = emails[rand.Intn(len(emails))]
		case 2:
			params[i] = statuses[rand.Intn(len(statuses))]
		case 3:
			params[i] = 1 + rand.Intn(1000)
		}
	}
	return params
}
