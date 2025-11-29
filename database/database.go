package database

import (
	"fmt"
	"sync"
	"time"
)

// database.go için ayrı mutex'ler
var (
	dbMu1 sync.Mutex
	dbMu2 sync.Mutex
)

// Bu fonksiyon database tarafında deadlock simüle ediyor.
// main.go içinden goroutine olarak çağrılıyor.
func StartDbDeadlock() {
	// Goroutine 1: önce dbMu1, sonra dbMu2
	go func() {
		dbMu1.Lock()
		fmt.Println("db-g1: dbMu1 alındı")
		time.Sleep(150 * time.Millisecond)

		fmt.Println("db-g1: dbMu2 bekliyor...")
		dbMu2.Lock() // <- deadlock tarafı 1 (database.go)
		fmt.Println("db-g1: dbMu2 alındı")

		dbMu2.Unlock()
		dbMu1.Unlock()
	}()

	// Goroutine 2: önce dbMu2, sonra dbMu1
	go func() {
		dbMu2.Lock()
		fmt.Println("db-g2: dbMu2 alındı")
		time.Sleep(150 * time.Millisecond)

		fmt.Println("db-g2: dbMu1 bekliyor...")
		dbMu1.Lock() // <- deadlock tarafı 2 (database.go)
		fmt.Println("db-g2: dbMu1 alındı")

		dbMu1.Unlock()
		dbMu2.Unlock()
	}()
}
