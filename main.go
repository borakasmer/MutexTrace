package main

import (
	"bytes"
	"fmt"
	"lockTrace/database"
	"log"
	"net/http"
	"os"
	"runtime/pprof"
	"runtime/trace"
	"strings"
	"sync"
	"time"
)

/*
brew install graphviz

go run main.go
go tool trace trace.out
*/

/*
go run .
# sonra:
#  - full dump  : http://localhost:6060/debug/goroutines
#  - short dump : http://localhost:6060/debug/goroutines/short
#  - sadece main.go  : http://localhost:6060/debug/goroutines/file?path=main.go
#  - sadece database.go : http://localhost:6060/debug/goroutines/file?path=database.go
*/

// Burayı KENDİ proje path'ine göre ayarla.
// Dump'ta senin yolun şuna benziyordu:
//
//	/Users/borakasmer/GolandProjects/lockTrace/main.go:61
//
// O yüzden filtreyi "GolandProjects/lockTrace" ile yapıyoruz.
const myCodeMarker = "GolandProjects/lockTrace"

var (
	mu1 sync.Mutex
	mu2 sync.Mutex
)

// /debug/... endpointlerini register eder
func registerDebugHandlers(mux *http.ServeMux) {
	// 1) TAM goroutine dump (hiç filtre yok)
	mux.HandleFunc("/debug/goroutines", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		// 2 → daha detaylı stack trace
		_ = pprof.Lookup("goroutine").WriteTo(w, 2)
	})

	// 2) KISA / FİLTRELİ goroutine dump
	// Sadece senin proje path'ini içeren satırları gösterir
	mux.HandleFunc("/debug/goroutines/short", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")

		var buf bytes.Buffer
		// Önce tüm goroutine dump'ını memory'e al
		if err := pprof.Lookup("goroutine").WriteTo(&buf, 2); err != nil {
			fmt.Fprintf(w, "pprof error: %v\n", err)
			return
		}

		// Dump'ı goroutine bloklarına ayır
		blocks := strings.Split(buf.String(), "\n\n")

		for _, b := range blocks {
			if strings.TrimSpace(b) == "" {
				continue
			}
			lines := strings.Split(b, "\n")

			// Bu goroutine içinde senin projenden satır var mı?
			var myLines []string
			for _, line := range lines {
				if strings.Contains(line, myCodeMarker) {
					myLines = append(myLines, line)
				}
			}
			if len(myLines) == 0 {
				// Sadece runtime / stdlib ise atla
				continue
			}

			// Kısa ve temiz çıktı
			fmt.Fprintln(w, "==== GOROUTINE ====")
			// İlk satır (goroutine header)
			fmt.Fprintln(w, lines[0])
			// Sadece senin dosyalarının geçtiği frame'leri yaz
			for _, ml := range myLines {
				fmt.Fprintln(w, "  ", ml)
			}
			fmt.Fprintln(w)
		}
	})

	// 3) Belirli bir dosyaya göre filtreli dump:
	//    /debug/goroutines/file?path=main.go
	//    /debug/goroutines/file?path=database.go
	mux.HandleFunc("/debug/goroutines/file", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")

		target := r.URL.Query().Get("path")
		if target == "" {
			fmt.Fprintln(w, "kullanım: /debug/goroutines/file?path=main.go veya database.go")
			return
		}

		var buf bytes.Buffer
		if err := pprof.Lookup("goroutine").WriteTo(&buf, 2); err != nil {
			fmt.Fprintf(w, "pprof error: %v\n", err)
			return
		}

		blocks := strings.Split(buf.String(), "\n\n")

		for _, b := range blocks {
			if strings.TrimSpace(b) == "" {
				continue
			}
			lines := strings.Split(b, "\n")

			var matches []string
			for _, line := range lines {
				if strings.Contains(line, target) {
					matches = append(matches, line)
				}
			}
			if len(matches) == 0 {
				continue
			}

			fmt.Fprintln(w, "==== MATCHED GOROUTINE ====")
			fmt.Fprintln(w, lines[0]) // header
			for _, m := range matches {
				fmt.Fprintln(w, "  ", m)
			}
			fmt.Fprintln(w)
		}
	})
}

func main() {

	// --- TRACE BAŞLAT ---
	f, err := os.Create("trace.out")
	if err != nil {
		panic(err)
	}
	trace.Start(f)
	/*
		// Otomatik durdurma (örnek)
		go func() {
			time.Sleep(3 * time.Second)
			trace.Stop()
			fmt.Println("TRACE BITTI -> trace.out olustu")
			os.Exit(0)
		}()*/

	// 1) DEBUG HTTP SERVER'I BAŞLAT
	mux := http.NewServeMux()
	registerDebugHandlers(mux)

	go func() {
		log.Println("debug server listening at:")
		log.Println("  full dump :  http://localhost:6060/debug/goroutines")
		log.Println("  short dump:  http://localhost:6060/debug/goroutines/short")
		log.Println("  file (main): http://localhost:6060/debug/goroutines/file?path=main.go")
		log.Println("  file (db)  : http://localhost:6060/debug/goroutines/file?path=database.go")
		if err := http.ListenAndServe("localhost:6060", mux); err != nil {
			log.Println("ListenAndServe error:", err)
		}
	}()

	// 2) main.go içindeki DEADLOCK ÖRNEĞİ (mu1/mu2)
	go func() {
		mu1.Lock()
		fmt.Println("g1: mu1 alındı")
		time.Sleep(100 * time.Millisecond)

		fmt.Println("g1: mu2 bekliyor...")
		mu2.Lock() // <- deadlock tarafı 1 (main.go)
		fmt.Println("g1: mu2 alındı")

		mu2.Unlock()
		mu1.Unlock()
	}()

	go func() {
		mu2.Lock()
		fmt.Println("g2: mu2 alındı")
		time.Sleep(100 * time.Millisecond)

		fmt.Println("g2: mu1 bekliyor...")
		mu1.Lock() // <- deadlock tarafı 2 (main.go)
		fmt.Println("g2: mu1 alındı")

		mu1.Unlock()
		mu2.Unlock()
	}()

	// 3) database.go içindeki DEADLOCK ÖRNEĞİNİ DE BAŞLAT
	go database.StartDbDeadlock()

	// 4) PROGRAMI YAŞAT
	// wg.Wait() kullanmıyoruz; yoksa runtime "fatal deadlock" deyip process'i öldürür.
	// Biz, HTTP debug endpoint'leri çalışmaya devam etsin istiyoruz.
	select {}
}
