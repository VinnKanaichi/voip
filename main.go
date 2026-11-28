package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/store/sqlstore"
	waLog "github.com/polymorfa/hypermeow/util/log"
	"github.com/purpshell/meowcaller"
	_ "modernc.org/sqlite"
)

type CallRequest struct {
	Phone    string `json:"phone"`
	FilePath string `json:"filePath"`
}

func main() {
	rawPhone, err := os.ReadFile("voip_phone.txt")
	if err != nil {
		panic("[VOIP] Buat file voip_phone.txt di File Manager berisi nomor bot (contoh: 6281234567890)")
	}
	botPhone := strings.TrimSpace(string(rawPhone))

	ctx := context.Background()
	dbLog := waLog.Stdout("Database", "WARN", true)
	container, err := sqlstore.New(ctx, "sqlite", "file:voip_session.db?_pragma=foreign_keys(1)", dbLog)
	if err != nil {
		panic(err)
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		panic(err)
	}

	clientLog := waLog.Stdout("Client", "WARN", true)
	waClient := whatsmeow.NewClient(deviceStore, clientLog)
	caller := meowcaller.NewClient(waClient)

	if err := waClient.Connect(); err != nil {
		panic(err)
	}

	if waClient.Store.ID == nil {
		time.Sleep(1500 * time.Millisecond)
		cleanPhone := strings.ReplaceAll(strings.TrimPrefix(botPhone, "+"), " ", "")
		code, err := waClient.PairPhone(
			ctx,
			cleanPhone,
			true,
			whatsmeow.PairClientChrome,
			"Chrome (Linux)",
		)
		if err != nil {
			panic(fmt.Errorf("[VOIP] Gagal meminta pairing code: %w", err))
		}

		fmt.Println("========================================")
		fmt.Println("KODE PAIRING VOIP:", code)
		fmt.Println("========================================")
	}

	http.HandleFunc("/playvc", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req CallRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		go func(phone, audioPath string) {
			callCtx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
			defer cancel()

			call, err := caller.Call(callCtx, phone)
			if err != nil {
				fmt.Println("[VOIP] Gagal menelepon:", err)
				_ = os.Remove(audioPath)
				return
			}

			mp3, err := meowcaller.MP3File(audioPath)
			if err != nil {
				fmt.Println("[VOIP] Gagal membaca MP3:", err)
				_ = call.Hangup()
				_ = os.Remove(audioPath)
				return
			}

			player := call.Play(mp3)
			player.OnFinish(func() {
				_ = call.Hangup()
				_ = os.Remove(audioPath)
			})
		}(req.Phone, req.FilePath)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "calling"})
	})

	fmt.Println("[VOIP] Bridge aktif di http://127.0.0.1:8085")
	http.ListenAndServe("127.0.0.1:8085", nil)
}
