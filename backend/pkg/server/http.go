package server

import (
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type WSMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

type HTTPServer struct {
	store       *EventStore
	bpf         *BPFManager
	router      *gin.Engine
	clients     map[*websocket.Conn]bool
	clientsMu   sync.RWMutex
	broadcast   chan *SQLEvent
	alertChan   chan *SecurityAlert
}

func NewHTTPServer(store *EventStore, bpf *BPFManager) *HTTPServer {
	s := &HTTPServer{
		store:     store,
		bpf:       bpf,
		router:    gin.Default(),
		clients:   make(map[*websocket.Conn]bool),
		broadcast: make(chan *SQLEvent, 1000),
		alertChan: make(chan *SecurityAlert, 1000),
	}

	s.setupRoutes()
	return s
}

func (s *HTTPServer) setupRoutes() {
	s.router.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})

	api := s.router.Group("/api")
	{
		api.GET("/events", s.getEvents)
		api.GET("/stats", s.getStats)
		api.GET("/query-stats", s.getQueryStats)
		api.GET("/slow-queries", s.getSlowQueries)
		api.GET("/ws", s.websocketHandler)

		alert := api.Group("/alerts")
		{
			alert.GET("", s.getAlerts)
			alert.GET("/stats", s.getAlertStats)
		}

		rules := api.Group("/rules")
		{
			rules.GET("", s.getRules)
			rules.POST("", s.createRule)
			rules.PUT("/:id", s.updateRule)
			rules.DELETE("/:id", s.deleteRule)
		}
	}

	s.router.Static("/", "./frontend/dist")
}

func (s *HTTPServer) Start(addr string) error {
	go s.broadcastEvents()
	go s.broadcastAlerts()
	go s.forwardEvents()
	return s.router.Run(addr)
}

func (s *HTTPServer) forwardEvents() {
	for event := range s.bpf.EventChan() {
		if alert := s.store.CheckSQLForAlerts(event); alert != nil {
			s.store.AddAlert(alert)
			s.alertChan <- alert
			if alert.Blocked {
				event.Status = "blocked"
				event.ErrorMessage = "Query blocked by security rule: " + alert.RuleName
			}
		}
		s.broadcast <- event
	}
}

func (s *HTTPServer) broadcastEvents() {
	for event := range s.broadcast {
		msg := WSMessage{
			Type: "event",
			Data: event,
		}
		s.broadcastMessage(msg)
	}
}

func (s *HTTPServer) broadcastAlerts() {
	for alert := range s.alertChan {
		msg := WSMessage{
			Type: "alert",
			Data: alert,
		}
		s.broadcastMessage(msg)
	}
}

func (s *HTTPServer) broadcastMessage(msg WSMessage) {
	s.clientsMu.RLock()
	defer s.clientsMu.RUnlock()

	for client := range s.clients {
		if err := client.WriteJSON(msg); err != nil {
			client.Close()
			delete(s.clients, client)
		}
	}
}

func (s *HTTPServer) websocketHandler(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}
	defer conn.Close()

	s.clientsMu.Lock()
	s.clients[conn] = true
	s.clientsMu.Unlock()

	events := s.store.GetEvents(100)
	for _, event := range events {
		msg := WSMessage{
			Type: "event",
			Data: event,
		}
		if err := conn.WriteJSON(msg); err != nil {
			break
		}
	}

	alerts := s.store.GetAlerts(50)
	for _, alert := range alerts {
		msg := WSMessage{
			Type: "alert",
			Data: alert,
		}
		if err := conn.WriteJSON(msg); err != nil {
			break
		}
	}

	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
	}

	s.clientsMu.Lock()
	delete(s.clients, conn)
	s.clientsMu.Unlock()
}

func (s *HTTPServer) getEvents(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	events := s.store.GetEvents(limit)
	c.JSON(http.StatusOK, gin.H{
		"data":  events,
		"total": len(events),
	})
}

func (s *HTTPServer) getStats(c *gin.Context) {
	stats := s.store.GetStats()
	c.JSON(http.StatusOK, stats)
}

func (s *HTTPServer) getQueryStats(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	stats := s.store.GetQueryStats(limit)
	c.JSON(http.StatusOK, gin.H{
		"data":  stats,
		"total": len(stats),
	})
}

func (s *HTTPServer) getSlowQueries(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	queries := s.store.GetSlowQueries(limit)
	c.JSON(http.StatusOK, gin.H{
		"data":  queries,
		"total": len(queries),
	})
}

func (s *HTTPServer) getAlerts(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	alerts := s.store.GetAlerts(limit)
	c.JSON(http.StatusOK, gin.H{
		"data":  alerts,
		"total": len(alerts),
	})
}

func (s *HTTPServer) getAlertStats(c *gin.Context) {
	stats := s.store.GetSecurityStats()
	c.JSON(http.StatusOK, stats)
}

func (s *HTTPServer) getRules(c *gin.Context) {
	rules := s.store.GetAlertRules()
	c.JSON(http.StatusOK, gin.H{
		"data":  rules,
		"total": len(rules),
	})
}

func (s *HTTPServer) createRule(c *gin.Context) {
	var rule AlertRule
	if err := c.ShouldBindJSON(&rule); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := s.store.AddAlertRule(&rule); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid regex pattern: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, rule)
}

func (s *HTTPServer) updateRule(c *gin.Context) {
	id := c.Param("id")
	var rule AlertRule
	if err := c.ShouldBindJSON(&rule); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := s.store.UpdateAlertRule(id, &rule); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, rule)
}

func (s *HTTPServer) deleteRule(c *gin.Context) {
	id := c.Param("id")
	s.store.DeleteAlertRule(id)
	c.JSON(http.StatusOK, gin.H{"message": "Rule deleted"})
}

func FormatDuration(ns int64) string {
	if ns < 1000 {
		return strconv.FormatInt(ns, 10) + "ns"
	}
	if ns < 1000000 {
		return strconv.FormatFloat(float64(ns)/1000, 'f', 2, 64) + "μs"
	}
	if ns < 1000000000 {
		return strconv.FormatFloat(float64(ns)/1000000, 'f', 2, 64) + "ms"
	}
	return strconv.FormatFloat(float64(ns)/1000000000, 'f', 2, 64) + "s"
}

func FormatTime(t time.Time) string {
	return t.Format("2006-01-02 15:04:05.000")
}
