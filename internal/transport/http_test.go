package transport

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"reserve-patrol/internal/notify"
	"reserve-patrol/internal/service"
	"reserve-patrol/internal/store"
)

func newTestHandler(t *testing.T) (*Handler, *service.Service) {
	t.Helper()
	st := store.New("")
	n := notify.NewInMemory()
	svc := service.New(st, n)
	return NewHandler(svc, nil), svc
}

func doPost(h *Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)
	return rec
}

func doGet(h *Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)
	return rec
}

func extractID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var m map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&m); err != nil {
		t.Fatalf("failed to decode response: %v, body: %s", err, rec.Body.String())
	}
	id, ok := m["id"].(string)
	if !ok {
		t.Fatalf("response has no id field: %s", rec.Body.String())
	}
	return id
}

func TestHTTPCreateGridAndOfficer(t *testing.T) {
	h, _ := newTestHandler(t)

	rec := doPost(h, "/api/grids", `{"code":"G001","name":"北山网格"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	gridID := extractID(t, rec)

	rec = doPost(h, "/api/officers", `{"name":"张三","phone":"13800000001"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	officerID := extractID(t, rec)

	rec = doGet(h, "/api/grids")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var grids []map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&grids)
	if len(grids) != 1 {
		t.Fatalf("expected 1 grid, got %d", len(grids))
	}

	rec = doPost(h, "/api/grids", `{"code":"G001","name":"南山"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate code, got %d", rec.Code)
	}

	_ = gridID
	_ = officerID
}

func TestHTTPFullTaskFlow(t *testing.T) {
	h, _ := newTestHandler(t)

	rec := doPost(h, "/api/grids", `{"code":"G001","name":"北山"}`)
	gridID := extractID(t, rec)

	rec = doPost(h, "/api/officers", `{"name":"张三","phone":"13800000001"}`)
	officerID := extractID(t, rec)

	taskBody := `{"grid_id":"` + gridID + `","date":"2026-08-17","route":[{"lat":30.0,"lng":120.0},{"lat":30.001,"lng":120.0},{"lat":30.002,"lng":120.0},{"lat":30.003,"lng":120.0},{"lat":30.004,"lng":120.0}]}`
	rec = doPost(h, "/api/tasks", taskBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	taskID := extractID(t, rec)

	rec = doPost(h, "/api/tasks/"+taskID+"/assign", `{"officer_id":"`+officerID+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 assign, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doPost(h, "/api/tasks/"+taskID+"/check-in", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 check-in, got %d: %s", rec.Code, rec.Body.String())
	}

	trajBody := `{"points":[{"seq":1,"lat":30.0,"lng":120.0},{"seq":2,"lat":30.001,"lng":120.0},{"seq":3,"lat":30.002,"lng":120.0},{"seq":4,"lat":30.003,"lng":120.0},{"seq":5,"lat":30.004,"lng":120.0}]}`
	rec = doPost(h, "/api/tasks/"+taskID+"/trajectory", trajBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 trajectory, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doPost(h, "/api/tasks/"+taskID+"/return-equipment", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 return-equipment, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doPost(h, "/api/tasks/"+taskID+"/submit", `{"record":"巡护正常"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 submit, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doPost(h, "/api/tasks/"+taskID+"/accept", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 accept, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doPost(h, "/api/tasks/"+taskID+"/archive", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 archive, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doGet(h, "/api/tasks/"+taskID)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 get task, got %d", rec.Code)
	}
}

func TestHTTPGridOccupiedConflict(t *testing.T) {
	h, _ := newTestHandler(t)

	rec := doPost(h, "/api/grids", `{"code":"G001","name":"北山"}`)
	gridID := extractID(t, rec)

	rec = doPost(h, "/api/officers", `{"name":"off1","phone":"111"}`)
	off1 := extractID(t, rec)
	rec = doPost(h, "/api/officers", `{"name":"off2","phone":"222"}`)
	off2 := extractID(t, rec)

	taskBody := `{"grid_id":"` + gridID + `","date":"2026-08-17","route":[{"lat":30.0,"lng":120.0}]}`
	rec = doPost(h, "/api/tasks", taskBody)
	task1 := extractID(t, rec)
	rec = doPost(h, "/api/tasks", taskBody)
	task2 := extractID(t, rec)

	rec = doPost(h, "/api/tasks/"+task1+"/assign", `{"officer_id":"`+off1+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doPost(h, "/api/tasks/"+task2+"/assign", `{"officer_id":"`+off2+`"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHTTPEventFlow(t *testing.T) {
	h, _ := newTestHandler(t)

	rec := doPost(h, "/api/grids", `{"code":"G001","name":"北山"}`)
	gridID := extractID(t, rec)
	rec = doPost(h, "/api/officers", `{"name":"张三","phone":"13800000001"}`)
	officerID := extractID(t, rec)

	taskBody := `{"grid_id":"` + gridID + `","date":"2026-08-17","route":[{"lat":30.0,"lng":120.0}]}`
	rec = doPost(h, "/api/tasks", taskBody)
	taskID := extractID(t, rec)

	rec = doPost(h, "/api/tasks/"+taskID+"/assign", `{"officer_id":"`+officerID+`"}`)
	rec = doPost(h, "/api/tasks/"+taskID+"/check-in", `{}`)

	eventBody := `{"task_id":"` + taskID + `","type":"fire","description":"发现火情","photos":["p1","p2"]}`
	rec = doPost(h, "/api/events", eventBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	eventID := extractID(t, rec)

	rec = doPost(h, "/api/events/"+eventID+"/review", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 review, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doPost(h, "/api/events/"+eventID+"/conclusion", `{"conclusion":"已扑灭"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 conclusion, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doPost(h, "/api/events/"+eventID+"/close", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 close, got %d: %s", rec.Code, rec.Body.String())
	}

	rec = doGet(h, "/api/tasks/"+taskID+"/events")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var events []map[string]interface{}
	json.NewDecoder(rec.Body).Decode(&events)
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
}

func TestHTTPHealthAndErrors(t *testing.T) {
	h, _ := newTestHandler(t)

	rec := doGet(h, "/api/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	rec = doGet(h, "/api/tasks/nonexistent")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	rec = doPost(h, "/api/grids", `{"code":"","name":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	rec = doPost(h, "/api/tasks/nonexistent/assign", `{"officer_id":"x"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}
