package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// สร้างโครงสร้างข้อมูลสำหรับแปลงเป็น JSON เก็บลง Redis
type UserLog struct {
	ID     int    `json:"id"`
	UserID int    `json:"user_id"`
	Action string `json:"action"`
}

func main() {
	ctx := context.Background()

	// 1. เชื่อมต่อ PostgreSQL Pool
	connStr := "postgres://myuser:mypassword@localhost:5432/benchmark_db?sslmode=disable"
	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		log.Fatalf("❌ ไม่สามารถเชื่อมต่อ psql ได้: %v", err)
	}
	defer pool.Close()

	// 2. เชื่อมต่อ Redis Client
	rdb := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
	})
	// เช็คว่า Redis พร้อมไหม
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("❌ ไม่สามารถเชื่อมต่อ Redis ได้: %v", err)
	}

	app := fiber.New()

	// 3. เส้นทาง API ความเร็วแสง
	app.Get("/user/:id", func(c *fiber.Ctx) error {
		userID := c.Params("id")
		cacheKey := "user:" + userID

		// 🔹 จังหวะที่ 1: ลองไปค้นหาใน Redis Cache ก่อน
		cachedData, err := rdb.Get(ctx, cacheKey).Result()
		if err == nil {
			// 🎉 เจอใน Cache! (Cache Hit) แปลง JSON ส่งกลับทันที ข้าม psql ไปเลย
			var userLog UserLog
			json.Unmarshal([]byte(cachedData), &userLog)
			return c.JSON(fiber.Map{"status": "success_from_cache", "data": userLog})
		}

		// 🔹 จังหวะที่ 2: ถ้าใน Redis ไม่มี (Cache Miss) ค่อยวิ่งไปถาม PostgreSQL
		var id int
		var uID int
		var action string
		querySQL := "SELECT id, user_id, action FROM test_logs WHERE user_id = $1 LIMIT 1"
		dbErr := pool.QueryRow(ctx, querySQL, userID).Scan(&id, &uID, &action)

		if dbErr != nil {
			return c.Status(404).JSON(fiber.Map{"status": "error", "message": "User not found"})
		}

		userLog := UserLog{ID: id, UserID: uID, Action: action}

		// 🔹 จังหวะที่ 3: เอาข้อมูลที่ได้จาก psql มาเซฟลง Redis ด้วย เพื่อให้รอบหน้าดึงได้ไว
		// ตั้งเวลาหมดอายุ (TTL) ไว้ 5 นาทีพอ เพื่อไม่ให้ RAM เต็มถาวร
		jsonData, _ := json.Marshal(userLog)
		rdb.Set(ctx, cacheKey, jsonData, 5*time.Minute)

		// พ่นข้อมูลกลับให้คนเรียกครั้งแรกแบบปกติ
		return c.JSON(fiber.Map{"status": "success_from_db", "data": userLog})
	})

	fmt.Println("🌐 API Server พร้อมลุยแบบมีระบบ Cache แล้วที่ http://localhost:8080")
	log.Fatal(app.Listen(":8080"))
}