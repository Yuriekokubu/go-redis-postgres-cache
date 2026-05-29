package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Row struct {
	UserID int
	Action string
}

func main() {
	ctx := context.Background()

	// เชื่อมต่อ PostgreSQL
	connStr := "postgres://myuser:mypassword@localhost:5432/benchmark_db?sslmode=disable"
	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		log.Fatalf("❌ ไม่สามารถเชื่อมต่อ psql ได้: %v", err)
	}
	defer pool.Close()

	// สร้างตารางถ้ายังไม่มี
	createTableSQL := `
	CREATE TABLE IF NOT EXISTS test_logs (
		id SERIAL PRIMARY KEY,
		user_id INT,
		action VARCHAR(255)
	);
	`
	_, err = pool.Exec(ctx, createTableSQL)
	if err != nil {
		log.Fatalf("❌ ไม่สามารถสร้าง table ได้: %v", err)
	}
	fmt.Println("✅ Table สร้างสำเร็จ (หรือมีอยู่แล้ว)")

	// Clear table เก่า
	_, err = pool.Exec(ctx, "TRUNCATE TABLE test_logs RESTART IDENTITY")
	if err != nil {
		log.Fatalf("❌ ไม่สามารถลบข้อมูลเก่าได้: %v", err)
	}

	totalRows := 1000000
	fmt.Printf("📊 เริ่มต้น COPY BULK INSERT %d rows (ก้อนเดียว)...\n", totalRows)

	startTime := time.Now()

	// ใช้ CopyFromRows ของ pgx - วิธีที่เร็วที่สุด!
	rows := make([][]interface{}, totalRows)
	for i := 0; i < totalRows; i++ {
		userID := 100000 + (i % 900000) // User ID ตั้งแต่ 100000 - 999999
		action := fmt.Sprintf("action_%d", i%10)
		rows[i] = []interface{}{userID, action}
	}

	// Bulk insert โดยใช้ COPY statement
	conn, err := pool.Acquire(ctx)
	if err != nil {
		log.Fatalf("❌ ไม่สามารถ acquire connection ได้: %v", err)
	}
	defer conn.Release()

	copyCount, err := conn.Conn().CopyFrom(
		ctx,
		pgx.Identifier{"test_logs"},
		[]string{"user_id", "action"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		log.Fatalf("❌ Error COPY: %v", err)
	}

	duration := time.Since(startTime)
	fmt.Printf("✅ COPY สำเร็จ! %d rows ถูก insert ใน %.2f วินาที\n", copyCount, duration.Seconds())
	fmt.Printf("⚡ ประสิทธิภาพ: %.0f rows/วินาที\n", float64(copyCount)/duration.Seconds())
}
