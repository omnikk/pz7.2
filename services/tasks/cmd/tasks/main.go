package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/omnikk/pz7/services/tasks/internal/client/authclient"
	httphandler "github.com/omnikk/pz7/services/tasks/internal/http"
	"github.com/omnikk/pz7/services/tasks/internal/repository"
	"github.com/omnikk/pz7/services/tasks/internal/service"
	"github.com/omnikk/pz7/shared/middleware"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	port := env("TASKS_PORT", "8082")

	// DSN Р Т‘Р В»РЎРЏ PostgreSQL РЎРѓР С•Р В±Р С‘РЎР‚Р В°Р ВµР С Р С‘Р В· Р С—Р ВµРЎР‚Р ВµР СР ВµР Р…Р Р…РЎвЂ№РЎвЂ¦ Р С•Р С”РЎР‚РЎС“Р В¶Р ВµР Р…Р С‘РЎРЏ.
	// Р вЂ™ docker-compose Р С•Р Р…Р С‘ Р С—РЎР‚Р С•Р С”Р С‘Р Р…РЎС“РЎвЂљРЎвЂ№, Р В»Р С•Р С”Р В°Р В»РЎРЉР Р…Р С• Р СР С•Р В¶Р Р…Р С• Р С—Р С•РЎРѓРЎвЂљР В°Р Р†Р С‘РЎвЂљРЎРЉ .env Р С‘Р В»Р С‘ РЎРЊР С”РЎРѓР С—Р С•РЎР‚РЎвЂљР С‘РЎР‚Р С•Р Р†Р В°РЎвЂљРЎРЉ Р Р†РЎР‚РЎС“РЎвЂЎР Р…РЎС“РЎР‹.
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		env("DB_HOST", "localhost"),
		env("DB_PORT", "5432"),
		env("DB_USER", "tasks_user"),
		env("DB_PASSWORD", "tasks_pass"),
		env("DB_NAME", "tasks_db"),
		env("DB_SSLMODE", "disable"),
	)

	repo, err := repository.NewPostgres(dsn)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer repo.Close()
	log.Printf("connected to postgres: %s@%s/%s",
		env("DB_USER", "tasks_user"),
		env("DB_HOST", "localhost"),
		env("DB_NAME", "tasks_db"))

	authURL := env("AUTH_BASE_URL", "http://localhost:8081")
	auth := authclient.New(authURL)

	svc := service.New(repo)
	handler := httphandler.NewWithAuth(svc, auth)

	// РџРѕСЂСЏРґРѕРє middleware РІР°Р¶РµРЅ (С‡РёС‚Р°С‚СЊ СЃРЅРёР·Сѓ РІРІРµСЂС… вЂ” РЅР°СЂСѓР¶РЅС‹Р№ РїСЂРёРјРµРЅСЏРµС‚СЃСЏ РїРѕСЃР»РµРґРЅРёРј):
	// 1) RequestID  вЂ” РїСЂРёСЃРІР°РёРІР°РµС‚ X-Request-ID, РґРѕР»Р¶РµРЅ Р±С‹С‚СЊ СЃР°РјС‹Рј РІРЅРµС€РЅРёРј РґР»СЏ РІСЃРµС… Р»РѕРіРѕРІ
	// 2) Logging    вЂ” РїРёС€РµС‚ access-log СЃ request-id
	// 3) Security   вЂ” РґРѕР±Р°РІР»СЏРµС‚ CSP/X-Frame-Options РєРѕ Р’РЎР•Рњ РѕС‚РІРµС‚Р°Рј (РґР°Р¶Рµ Рє 401/403)
	// 4) CSRF       вЂ” РїСЂРѕРІРµСЂСЏРµС‚ С‚РѕРєРµРЅ РґР»СЏ POST/PATCH/DELETE
	var mux http.Handler = handler.Routes()
	mux = middleware.CSRFProtection(mux)
	mux = middleware.SecurityHeaders(mux)
	mux = middleware.Logging(mux)
	mux = middleware.RequestID(mux)

	log.Printf("Tasks service starting on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Tasks service failed: %v", err)
	}
}
