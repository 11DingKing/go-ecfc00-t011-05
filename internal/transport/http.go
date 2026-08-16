package transport

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"reserve-patrol/internal/domain"
	"reserve-patrol/internal/service"
)

type Handler struct {
	service *service.Service
	logger  *slog.Logger
}

func NewHandler(svc *service.Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: svc, logger: logger}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", h.health)

	mux.HandleFunc("POST /api/grids", h.createGrid)
	mux.HandleFunc("GET /api/grids", h.listGrids)

	mux.HandleFunc("POST /api/officers", h.createOfficer)
	mux.HandleFunc("GET /api/officers", h.listOfficers)

	mux.HandleFunc("POST /api/tasks", h.createTask)
	mux.HandleFunc("GET /api/tasks", h.listTasks)
	mux.HandleFunc("GET /api/tasks/{id}", h.getTask)
	mux.HandleFunc("POST /api/tasks/{id}/assign", h.assignTask)
	mux.HandleFunc("POST /api/tasks/{id}/check-in", h.checkIn)
	mux.HandleFunc("POST /api/tasks/{id}/return-equipment", h.returnEquipment)
	mux.HandleFunc("POST /api/tasks/{id}/trajectory", h.uploadTrajectory)
	mux.HandleFunc("POST /api/tasks/{id}/submit", h.submitTask)
	mux.HandleFunc("POST /api/tasks/{id}/accept", h.acceptTask)
	mux.HandleFunc("POST /api/tasks/{id}/reject", h.rejectTask)
	mux.HandleFunc("POST /api/tasks/{id}/archive", h.archiveTask)
	mux.HandleFunc("POST /api/tasks/{id}/cancel", h.cancelTask)
	mux.HandleFunc("GET /api/tasks/{id}/events", h.listTaskEvents)

	mux.HandleFunc("POST /api/events", h.reportEvent)
	mux.HandleFunc("GET /api/events", h.listEvents)
	mux.HandleFunc("GET /api/events/{id}", h.getEvent)
	mux.HandleFunc("POST /api/events/{id}/review", h.startReview)
	mux.HandleFunc("POST /api/events/{id}/conclusion", h.fillConclusion)
	mux.HandleFunc("POST /api/events/{id}/close", h.closeEvent)

	return mux
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *Handler) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrTaskNotFound),
		errors.Is(err, domain.ErrEventNotFound),
		errors.Is(err, domain.ErrGridNotFound),
		errors.Is(err, domain.ErrOfficerNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrGridOccupied),
		errors.Is(err, domain.ErrOfficerBusy),
		errors.Is(err, domain.ErrEquipmentUnreturned),
		errors.Is(err, domain.ErrLowCoverage),
		errors.Is(err, domain.ErrIncompleteRecord),
		errors.Is(err, domain.ErrInvalidTransition),
		errors.Is(err, domain.ErrDuplicateGridCode):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrTrajectoryQueued):
		writeJSON(w, http.StatusAccepted, map[string]string{
			"status":  "queued",
			"message": "trajectory cached locally, will retry when signal returns",
		})
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func decodeJSON(r *http.Request, v interface{}) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) createGrid(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Code == "" || req.Name == "" {
		writeError(w, http.StatusBadRequest, "code and name are required")
		return
	}
	grid, err := h.service.CreateGrid(req.Code, req.Name)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, grid)
}

func (h *Handler) listGrids(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.service.ListGrids())
}

func (h *Handler) createOfficer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	officer, err := h.service.CreateOfficer(req.Name, req.Phone)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, officer)
}

func (h *Handler) listOfficers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.service.ListOfficers())
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GridID string                 `json:"grid_id"`
		Date   string                 `json:"date"`
		Route  []domain.RouteWaypoint `json:"route"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.GridID == "" || req.Date == "" {
		writeError(w, http.StatusBadRequest, "grid_id and date are required")
		return
	}
	task, err := h.service.CreateTask(req.GridID, req.Date, req.Route)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.service.ListTasks())
}

func (h *Handler) getTask(w http.ResponseWriter, r *http.Request) {
	task, err := h.service.GetTask(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) assignTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OfficerID string `json:"officer_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	task, err := h.service.AssignTask(r.PathValue("id"), req.OfficerID)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) checkIn(w http.ResponseWriter, r *http.Request) {
	task, err := h.service.CheckIn(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) returnEquipment(w http.ResponseWriter, r *http.Request) {
	task, err := h.service.ReturnEquipment(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) uploadTrajectory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Points []domain.TrajectoryPoint `json:"points"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	task, err := h.service.UploadTrajectory(r.PathValue("id"), req.Points)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) submitTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Record string `json:"record"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	task, err := h.service.SubmitTask(r.PathValue("id"), req.Record)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) acceptTask(w http.ResponseWriter, r *http.Request) {
	task, err := h.service.AcceptTask(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) rejectTask(w http.ResponseWriter, r *http.Request) {
	task, err := h.service.RejectTask(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) archiveTask(w http.ResponseWriter, r *http.Request) {
	task, err := h.service.ArchiveTask(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) cancelTask(w http.ResponseWriter, r *http.Request) {
	task, err := h.service.CancelTask(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (h *Handler) listTaskEvents(w http.ResponseWriter, r *http.Request) {
	events := h.service.EventsByTask(r.PathValue("id"))
	writeJSON(w, http.StatusOK, events)
}

func (h *Handler) reportEvent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TaskID      string           `json:"task_id"`
		Type        domain.EventType `json:"type"`
		Description string           `json:"description"`
		Photos      []string         `json:"photos"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.TaskID == "" || req.Type == "" {
		writeError(w, http.StatusBadRequest, "task_id and type are required")
		return
	}
	event, err := h.service.ReportEvent(req.TaskID, req.Type, req.Description, req.Photos)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, event)
}

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.service.ListEvents())
}

func (h *Handler) getEvent(w http.ResponseWriter, r *http.Request) {
	event, err := h.service.GetEvent(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, event)
}

func (h *Handler) startReview(w http.ResponseWriter, r *http.Request) {
	event, err := h.service.StartReview(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, event)
}

func (h *Handler) fillConclusion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Conclusion string `json:"conclusion"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	event, err := h.service.FillConclusion(r.PathValue("id"), req.Conclusion)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, event)
}

func (h *Handler) closeEvent(w http.ResponseWriter, r *http.Request) {
	event, err := h.service.CloseEvent(r.PathValue("id"))
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, event)
}
