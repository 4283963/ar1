package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

type HumidityReading struct {
	ShelfID    string  `json:"shelfId"`
	ShelfName  string  `json:"shelfName"`
	Level      string  `json:"level"`
	Humidity   float64 `json:"humidity"`
	Timestamp  int64   `json:"timestamp"`
}

type FanControl struct {
	ShelfID    string `json:"shelfId"`
	ShelfName  string `json:"shelfName"`
	FanOn      bool   `json:"fanOn"`
	ManualMode bool   `json:"manualMode"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type FanRequest struct {
	ShelfID string `json:"shelfId" binding:"required"`
}

var db *sql.DB
var humidityThreshold float64 = 70.0
var safeHumidityThreshold float64 = 60.0
var fanControls = make(map[string]*FanControl)

func main() {
	initConfig()
	initDB()
	if db != nil {
		defer db.Close()
	}

	r := gin.Default()

	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowMethods = []string{"GET", "POST", "OPTIONS"}
	config.AllowHeaders = []string{"Origin", "Content-Type"}
	r.Use(cors.New(config))

	r.POST("/api/humidity", handleHumidityData)
	r.GET("/api/humidity/latest", getLatestHumidity)
	r.GET("/api/humidity/history", getHumidityHistory)
	r.POST("/api/fan/on", handleFanOn)
	r.GET("/api/fan/status", getFanStatus)
	r.GET("/api/fan/commands", getFanCommands)

	port := os.Getenv("SERVER_PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("JOSS Core server starting on port %s...", port)
	r.Run(":" + port)
}

func initConfig() {
	if threshold := os.Getenv("HUMIDITY_THRESHOLD"); threshold != "" {
		if t, err := strconv.ParseFloat(threshold, 64); err == nil {
			humidityThreshold = t
		}
	}
	threshold := os.Getenv("SAFE_HUMIDITY_THRESHOLD")
	if threshold == "" {
		threshold = "60.0"
	}
	if t, err := strconv.ParseFloat(threshold, 64); err == nil {
		safeHumidityThreshold = t
	}
}

func initDB() {
	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
	user := os.Getenv("DB_USER")
	password := os.Getenv("DB_PASSWORD")
	dbname := os.Getenv("DB_NAME")

	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "3306"
	}
	if user == "" {
		user = "root"
	}
	if dbname == "" {
		dbname = "joss_db"
	}

	if password == "" {
		log.Println("Warning: DB_PASSWORD not set, using empty password")
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=true",
		user, password, host, port, dbname)

	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Printf("Warning: Failed to open database connection: %v", err)
		log.Println("Running in demo mode without database...")
		db = nil
		return
	}

	if err := db.Ping(); err != nil {
		log.Printf("Warning: Could not connect to MySQL: %v", err)
		log.Println("Running in demo mode without database...")
		db.Close()
		db = nil
		return
	}

	createTable()
	log.Println("Database connection established")
}

func createTable() {
	query := `
	CREATE TABLE IF NOT EXISTS humidity_readings (
		id BIGINT AUTO_INCREMENT PRIMARY KEY,
		shelf_id VARCHAR(50) NOT NULL,
		shelf_name VARCHAR(100) NOT NULL,
		level VARCHAR(20) NOT NULL,
		humidity DECIMAL(5,2) NOT NULL,
		timestamp BIGINT NOT NULL,
		INDEX idx_shelf_id (shelf_id),
		INDEX idx_timestamp (timestamp)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`

	_, err := db.Exec(query)
	if err != nil {
		log.Printf("Failed to create humidity_readings table: %v", err)
	}

	query2 := `
	CREATE TABLE IF NOT EXISTS fan_controls (
		id BIGINT AUTO_INCREMENT PRIMARY KEY,
		shelf_id VARCHAR(50) NOT NULL UNIQUE,
		shelf_name VARCHAR(100) NOT NULL,
		fan_on TINYINT(1) DEFAULT 0,
		manual_mode TINYINT(1) DEFAULT 0,
		updated_at BIGINT NOT NULL,
		INDEX idx_shelf_id (shelf_id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;`

	_, err = db.Exec(query2)
	if err != nil {
		log.Printf("Failed to create fan_controls table: %v", err)
	}

	loadFanControlsFromDB()
}

func handleHumidityData(c *gin.Context) {
	var readings []HumidityReading
	if err := c.ShouldBindJSON(&readings); err != nil {
		log.Printf("Failed to bind JSON: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request format"})
		return
	}

	if len(readings) == 0 {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "count": 0})
		return
	}

	if db != nil {
		for _, r := range readings {
			if r.ShelfID == "" || r.Level == "" {
				continue
			}
			_, err := db.Exec(
				"INSERT INTO humidity_readings (shelf_id, shelf_name, level, humidity, timestamp) VALUES (?, ?, ?, ?, ?)",
				r.ShelfID, r.ShelfName, r.Level, r.Humidity, r.Timestamp,
			)
			if err != nil {
				log.Printf("Failed to insert reading: %v", err)
			}
		}
	}

	broadcastLatest(readings)

	checkAndAutoStopFan(readings)

	commands := getAllFanCommands()
	c.JSON(http.StatusOK, gin.H{
		"status":   "ok",
		"count":    len(readings),
		"fanCommands": commands,
	})
}

var latestReadings = make(map[string]HumidityReading)
var listeners = make(map[chan string]bool)

func broadcastLatest(readings []HumidityReading) {
	for _, r := range readings {
		key := r.ShelfID + "_" + r.Level
		latestReadings[key] = r
	}

	data, _ := json.Marshal(getAllLatest())
	for ch := range listeners {
		select {
		case ch <- string(data):
		default:
		}
	}
}

func getAllLatest() []HumidityReading {
	result := make([]HumidityReading, 0, len(latestReadings))
	for _, r := range latestReadings {
		result = append(result, r)
	}
	return result
}

func getLatestHumidity(c *gin.Context) {
	if len(latestReadings) > 0 {
		c.JSON(http.StatusOK, getAllLatest())
		return
	}

	if db == nil {
		c.JSON(http.StatusOK, []HumidityReading{})
		return
	}

	rows, err := db.Query(`
		SELECT shelf_id, shelf_name, level, humidity, timestamp
		FROM humidity_readings
		WHERE (shelf_id, level, timestamp) IN (
			SELECT shelf_id, level, MAX(timestamp)
			FROM humidity_readings
			GROUP BY shelf_id, level
		)
	`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	var readings []HumidityReading
	for rows.Next() {
		var r HumidityReading
		err := rows.Scan(&r.ShelfID, &r.ShelfName, &r.Level, &r.Humidity, &r.Timestamp)
		if err != nil {
			continue
		}
		readings = append(readings, r)
		key := r.ShelfID + "_" + r.Level
		latestReadings[key] = r
	}

	c.JSON(http.StatusOK, readings)
}

func getHumidityHistory(c *gin.Context) {
	shelfID := c.Query("shelfId")
	level := c.Query("level")

	query := `
		SELECT shelf_id, shelf_name, level, humidity, timestamp
		FROM humidity_readings
		WHERE 1=1
	`
	args := []interface{}{}

	if shelfID != "" {
		query += " AND shelf_id = ?"
		args = append(args, shelfID)
	}
	if level != "" {
		query += " AND level = ?"
		args = append(args, level)
	}

	query += " ORDER BY timestamp DESC LIMIT 100"

	if db == nil {
		c.JSON(http.StatusOK, []HumidityReading{})
		return
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	var readings []HumidityReading
	for rows.Next() {
		var r HumidityReading
		err := rows.Scan(&r.ShelfID, &r.ShelfName, &r.Level, &r.Humidity, &r.Timestamp)
		if err != nil {
			continue
		}
		readings = append(readings, r)
	}

	c.JSON(http.StatusOK, readings)
}

func loadFanControlsFromDB() {
	if db == nil {
		return
	}
	rows, err := db.Query("SELECT shelf_id, shelf_name, fan_on, manual_mode, updated_at FROM fan_controls")
	if err != nil {
		log.Printf("Failed to load fan controls: %v", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var fc FanControl
		var fanOn, manualMode int8
		err := rows.Scan(&fc.ShelfID, &fc.ShelfName, &fanOn, &manualMode, &fc.UpdatedAt)
		if err != nil {
			continue
		}
		fc.FanOn = fanOn == 1
		fc.ManualMode = manualMode == 1
		fanControls[fc.ShelfID] = &fc
	}
	log.Printf("Loaded %d fan controls from DB", len(fanControls))
}

func updateFanControlInDB(shelfID, shelfName string, fanOn, manualMode bool) error {
	now := time.Now().UnixMilli()
	fanControls[shelfID] = &FanControl{
		ShelfID:    shelfID,
		ShelfName:  shelfName,
		FanOn:      fanOn,
		ManualMode: manualMode,
		UpdatedAt:  now,
	}

	if db == nil {
		return nil
	}

	fanOnInt := 0
	if fanOn {
		fanOnInt = 1
	}
	manualModeInt := 0
	if manualMode {
		manualModeInt = 1
	}

	_, err := db.Exec(`
		INSERT INTO fan_controls (shelf_id, shelf_name, fan_on, manual_mode, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			shelf_name = VALUES(shelf_name),
			fan_on = VALUES(fan_on),
			manual_mode = VALUES(manual_mode),
			updated_at = VALUES(updated_at)
	`, shelfID, shelfName, fanOnInt, manualModeInt, now)

	return err
}

func getAllFanCommands() map[string]interface{} {
	commands := make(map[string]interface{})
	for shelfID, fc := range fanControls {
		if fc.FanOn {
			commands[shelfID] = map[string]interface{}{
				"fanOn":      fc.FanOn,
				"manualMode": fc.ManualMode,
				"shelfName":  fc.ShelfName,
			}
		}
	}
	return commands
}

func checkAndAutoStopFan(readings []HumidityReading) {
	shelfHumidity := make(map[string]float64)
	for _, r := range readings {
		if current, ok := shelfHumidity[r.ShelfID]; !ok || r.Humidity > current {
			shelfHumidity[r.ShelfID] = r.Humidity
		}
	}

	for shelfID, maxHumidity := range shelfHumidity {
		fc, ok := fanControls[shelfID]
		if !ok || !fc.FanOn || !fc.ManualMode {
			continue
		}
		if maxHumidity < safeHumidityThreshold {
			log.Printf("[%s] 湿度已降到 %.1f%% (安全线 %.1f%%)，自动关闭排风扇", fc.ShelfName, maxHumidity, safeHumidityThreshold)
			updateFanControlInDB(shelfID, fc.ShelfName, false, false)
		}
	}
}

func handleFanOn(c *gin.Context) {
	var req FanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "shelfId is required"})
		return
	}

	shelfName := req.ShelfID
	for _, r := range latestReadings {
		if r.ShelfID == req.ShelfID {
			shelfName = r.ShelfName
			break
		}
	}

	log.Printf("[%s] 收到手动开启排风扇请求", shelfName)
	err := updateFanControlInDB(req.ShelfID, shelfName, true, true)
	if err != nil {
		log.Printf("Failed to update fan control in DB: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update fan control"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "ok",
		"shelfId":  req.ShelfID,
		"shelfName": shelfName,
		"fanOn":    true,
		"manualMode": true,
		"message":  "排风扇已开启，将加速空气对流直到湿度降到安全线以下",
	})
}

func getFanStatus(c *gin.Context) {
	result := make([]FanControl, 0, len(fanControls))
	for _, fc := range fanControls {
		result = append(result, *fc)
	}
	c.JSON(http.StatusOK, result)
}

func getFanCommands(c *gin.Context) {
	commands := getAllFanCommands()
	c.JSON(http.StatusOK, gin.H{
		"fanCommands": commands,
		"safeThreshold": safeHumidityThreshold,
	})
}
