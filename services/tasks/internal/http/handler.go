package httphandler

import (
	"context"
	"encoding/json"
	"errors" // <-- СЃСЋРґР°
	"html"
	"log"
	"net/http"
	"strings"

	"github.com/omnikk/pz7/services/tasks/internal/client/authclient"
	"github.com/omnikk/pz7/services/tasks/internal/service"
	"github.com/omnikk/pz7/shared/middleware"
)

type AuthVerifier interface {
	Verify(ctx context.Context, token, sessionCookie, requestID string) (string, error)
}

type Handler struct {
	svc  *service.TaskService
	auth AuthVerifier
}

func NewWithAuth(svc *service.TaskService, auth AuthVerifier) *Handler {
	return &Handler{svc: svc, auth: auth}
}

func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/tasks", h.tasksCollection)
	mux.HandleFunc("/v1/tasks/search", h.searchTasks)                     // Р В±Р ВµР В·Р С•Р С—Р В°РЎРѓР Р…РЎвЂ№Р в„– Р С—Р С•Р С‘РЎРѓР С”
	mux.HandleFunc("/v1/tasks/searchvulnerable", h.searchTasksVulnerable) // РЎС“РЎРЏР В·Р Р†Р С‘Р СРЎвЂ№Р в„–, Р Т‘Р В»РЎРЏ Р Т‘Р ВµР СР С•Р Р…РЎРѓРЎвЂљРЎР‚Р В°РЎвЂ Р С‘Р С‘
	mux.HandleFunc("/v1/tasks/", h.taskItem)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// internalError РІР‚вЂќ Р ВµР Т‘Р С‘Р Р…Р В°РЎРЏ РЎвЂљР С•РЎвЂЎР С”Р В° Р Р†Р С•Р В·Р Р†РЎР‚Р В°РЎвЂљР В° 500-Р С•РЎв‚¬Р С‘Р В±Р С•Р С”.
// Р вЂќР ВµРЎвЂљР В°Р В»РЎРЉ Р С—Р В°Р Т‘Р В°Р ВµРЎвЂљ Р Р† Р В»Р С•Р С–, Р С”Р В»Р С‘Р ВµР Р…РЎвЂљРЎС“ РІР‚вЂќ Р С•Р В±РЎвЂ°Р ВµР Вµ РЎРѓР С•Р С•Р В±РЎвЂ°Р ВµР Р…Р С‘Р Вµ (Р Р…Р Вµ РЎРѓР Р†Р ВµРЎвЂљР С‘Р С Р Р†Р Р…РЎС“РЎвЂљРЎР‚РЎРЉ РЎРѓР С‘РЎРѓРЎвЂљР ВµР СРЎвЂ№).
func internalError(w http.ResponseWriter, rid string, err error, where string) {
	log.Printf("[%s] %s: %v", rid, where, err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

func (h *Handler) checkAuth(ctx context.Context, r *http.Request) (string, int) {
	rid := r.Header.Get(middleware.RequestIDHeader)

	// 1) Bearer-С‚РѕРєРµРЅ (РєР°Рє РІ РџР— 5)
	authHeader := r.Header.Get("Authorization")
	token := strings.TrimPrefix(authHeader, "Bearer ")
	if token == authHeader {
		// РїСЂРµС„РёРєСЃР° РЅРµ Р±С‹Р»Рѕ вЂ” Р·РЅР°С‡РёС‚ СЌС‚Рѕ РЅРµ Bearer
		token = ""
	}

	// 2) session cookie (РџР— 6)
	var sessionCookie string
	if c, err := r.Cookie("session"); err == nil {
		sessionCookie = c.Value
	}

	if token == "" && sessionCookie == "" {
		return rid, http.StatusUnauthorized
	}

	subject, err := h.auth.Verify(ctx, token, sessionCookie, rid)
	if err != nil {
		if errors.Is(err, authclient.ErrUnauthorized) {
			return rid, http.StatusUnauthorized
		}
		log.Printf("[%s] auth service unavailable: %v", rid, err)
		return rid, http.StatusServiceUnavailable
	}
	log.Printf("[%s] auth ok, subject=%s", rid, subject)
	return rid, 0
}

func (h *Handler) tasksCollection(w http.ResponseWriter, r *http.Request) {
	rid, errStatus := h.checkAuth(r.Context(), r)
	if errStatus != 0 {
		writeJSON(w, errStatus, map[string]string{"error": http.StatusText(errStatus)})
		return
	}
	switch r.Method {
	case http.MethodPost:
		h.createTask(w, r, rid)
	case http.MethodGet:
		h.listTasks(w, r, rid)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) taskItem(w http.ResponseWriter, r *http.Request) {
	rid, errStatus := h.checkAuth(r.Context(), r)
	if errStatus != 0 {
		writeJSON(w, errStatus, map[string]string{"error": http.StatusText(errStatus)})
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/tasks/")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing task id"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		h.getTask(w, r, rid, id)
	case http.MethodPatch:
		h.updateTask(w, r, rid, id)
	case http.MethodDelete:
		h.deleteTask(w, r, rid, id)
	default:
		http.NotFound(w, r)
	}
}

type createRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	DueDate     string `json:"due_date"`
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request, rid string) {
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Title == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	// description РїСЂРѕС…РѕРґРёС‚ С‡РµСЂРµР· html.EscapeString: <script> в†’ &lt;script&gt;
	// РџСЂРё РІС‹РІРѕРґРµ РѕР±СЂР°С‚РЅРѕ РІ Р»СЋР±РѕР№ HTML-РєРѕРЅС‚РµРєСЃС‚ Р±СЂР°СѓР·РµСЂ СѓРІРёРґРёС‚ Р±РµР·РѕРїР°СЃРЅС‹Р№ С‚РµРєСЃС‚.
	// (Р­С‚Рѕ РєРѕРјРїСЂРѕРјРёСЃСЃРЅРѕРµ СЂРµС€РµРЅРёРµ: РїСЂР°РІРёР»СЊРЅРѕ СЌРєСЂР°РЅРёСЂРѕРІР°С‚СЊ РЅР° Р’Р«Р’РћР”Р•, Р° РЅРµ РЅР° Р’РҐРћР”Р•,
	//  РЅРѕ РґР»СЏ СѓС‡РµР±РЅРѕР№ СЂР°Р±РѕС‚С‹ СЌРєСЂР°РЅРёСЂСѓРµРј Р·Р°СЂР°РЅРµРµ.)
	safeDescription := html.EscapeString(req.Description)
	task, err := h.svc.Create(req.Title, safeDescription, req.DueDate)
	if err != nil {
		internalError(w, rid, err, "create task")
		return
	}
	log.Printf("[%s] task created: %s", rid, task.ID)
	writeJSON(w, http.StatusCreated, task)
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request, rid string) {
	tasks, err := h.svc.List()
	if err != nil {
		internalError(w, rid, err, "list tasks")
		return
	}
	log.Printf("[%s] list tasks: %d items", rid, len(tasks))
	writeJSON(w, http.StatusOK, tasks)
}

func (h *Handler) getTask(w http.ResponseWriter, r *http.Request, rid, id string) {
	task, ok, err := h.svc.Get(id)
	if err != nil {
		internalError(w, rid, err, "get task")
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}
	writeJSON(w, http.StatusOK, task)
}

type updateRequest struct {
	Title *string `json:"title"`
	Done  *bool   `json:"done"`
}

func (h *Handler) updateTask(w http.ResponseWriter, r *http.Request, rid, id string) {
	var req updateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	task, ok, err := h.svc.Update(id, req.Title, req.Done)
	if err != nil {
		internalError(w, rid, err, "update task")
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) deleteTask(w http.ResponseWriter, r *http.Request, rid, id string) {
	ok, err := h.svc.Delete(id)
	if err != nil {
		internalError(w, rid, err, "delete task")
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- Р С—Р С•Р С‘РЎРѓР С” ----

func (h *Handler) searchTasks(w http.ResponseWriter, r *http.Request) {
	rid, errStatus := h.checkAuth(r.Context(), r)
	if errStatus != 0 {
		writeJSON(w, errStatus, map[string]string{"error": http.StatusText(errStatus)})
		return
	}
	title := r.URL.Query().Get("title")
	tasks, err := h.svc.Search(title)
	if err != nil {
		internalError(w, rid, err, "search")
		return
	}
	log.Printf("[%s] search title=%q: %d items", rid, title, len(tasks))
	writeJSON(w, http.StatusOK, tasks)
}

func (h *Handler) searchTasksVulnerable(w http.ResponseWriter, r *http.Request) {
	rid, errStatus := h.checkAuth(r.Context(), r)
	if errStatus != 0 {
		writeJSON(w, errStatus, map[string]string{"error": http.StatusText(errStatus)})
		return
	}
	title := r.URL.Query().Get("title")
	tasks, err := h.svc.SearchVulnerable(title)
	if err != nil {
		internalError(w, rid, err, "search vulnerable")
		return
	}
	log.Printf("[%s] VULNERABLE search title=%q: %d items", rid, title, len(tasks))
	writeJSON(w, http.StatusOK, tasks)
}
