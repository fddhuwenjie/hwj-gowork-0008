package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kiln-service/internal/kiln"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time { return c.now }

func TestHTTPFlow(t *testing.T) {
	clock := &fakeClock{now: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}
	repo := kiln.NewRepository(clock)
	handler := NewHandler(repo)

	// 创建窑炉
	kilnBody := []byte(`{"name":"测试窑炉"}`)
	req := httptest.NewRequest(http.MethodPost, "/kilns", bytes.NewReader(kilnBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建窑炉状态码 %d", w.Code)
	}
	var kilnResp kiln.Kiln
	_ = json.Unmarshal(w.Body.Bytes(), &kilnResp)

	// 创建批次
	batchBody := []byte(`{"setpoint_limit":1200}`)
	req = httptest.NewRequest(http.MethodPost, "/kilns/"+kilnResp.ID+"/batches", bytes.NewReader(batchBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建批次状态码 %d，响应 %s", w.Code, w.Body.String())
	}
	var batchResp kiln.Batch
	_ = json.Unmarshal(w.Body.Bytes(), &batchResp)

	// 添加读数
	readingBody := []byte(`{"time":"2024-01-01T00:01:00Z","temperature":1250}`)
	req = httptest.NewRequest(http.MethodPost, "/batches/"+batchResp.ID+"/readings", bytes.NewReader(readingBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("添加读数状态码 %d，响应 %s", w.Code, w.Body.String())
	}

	// 结束批次
	req = httptest.NewRequest(http.MethodPost, "/batches/"+batchResp.ID+"/end", nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("结束批次状态码 %d，响应 %s", w.Code, w.Body.String())
	}

	// 查询摘要
	req = httptest.NewRequest(http.MethodGet, "/batches/"+batchResp.ID+"/summary", nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("查询摘要状态码 %d", w.Code)
	}
	var summary kiln.Summary
	_ = json.Unmarshal(w.Body.Bytes(), &summary)
	if summary.PeakTemperature != 1250.0 {
		t.Fatalf("峰值温度应为 1250，实际 %f", summary.PeakTemperature)
	}
	if len(summary.OverTempIntervals) != 1 {
		t.Fatalf("超温区间数量应为 1，实际 %d", len(summary.OverTempIntervals))
	}
}

func TestAddReadingToClosedBatchReturnsConflict(t *testing.T) {
	clock := &fakeClock{now: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}
	repo := kiln.NewRepository(clock)
	handler := NewHandler(repo)
	kilnObj, _ := repo.CreateKiln("测试窑炉")
	batch, _ := repo.CreateBatch(kilnObj.ID, 1000)
	if _, err := repo.EndBatch(batch.ID); err != nil {
		t.Fatalf("结束批次失败: %v", err)
	}

	body := []byte(`{"time":"2024-01-01T00:01:00Z","temperature":900}`)
	req := httptest.NewRequest(http.MethodPost, "/batches/"+batch.ID+"/readings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("已结束批次追加读数状态码 = %d, want %d; response=%s", w.Code, http.StatusConflict, w.Body.String())
	}
}

// TestAddReadingStatusCodes 校验追加读数接口的错误状态码映射，
// 确保客户端可按状态码区分“批次已结束（状态冲突）”、“批次不存在”与“时间非法”。
func TestAddReadingStatusCodes(t *testing.T) {
	clock := &fakeClock{now: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}
	repo := kiln.NewRepository(clock)
	handler := NewHandler(repo)

	t.Run("已结束批次返回409状态冲突", func(t *testing.T) {
		kilnObj, _ := repo.CreateKiln("测试窑炉")
		batch, _ := repo.CreateBatch(kilnObj.ID, 1000)
		if _, err := repo.EndBatch(batch.ID); err != nil {
			t.Fatalf("结束批次失败: %v", err)
		}
		body := []byte(`{"time":"2024-01-01T00:01:00Z","temperature":900}`)
		req := httptest.NewRequest(http.MethodPost, "/batches/"+batch.ID+"/readings", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusConflict {
			t.Fatalf("已结束批次追加读数状态码 = %d, want %d; response=%s", w.Code, http.StatusConflict, w.Body.String())
		}
	})

	t.Run("不存在的批次返回404", func(t *testing.T) {
		body := []byte(`{"time":"2024-01-01T00:01:00Z","temperature":900}`)
		req := httptest.NewRequest(http.MethodPost, "/batches/batch-not-exist/readings", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("不存在的批次追加读数状态码 = %d, want %d; response=%s", w.Code, http.StatusNotFound, w.Body.String())
		}
	})

	t.Run("时间早于开始时间返回400", func(t *testing.T) {
		kilnObj, _ := repo.CreateKiln("时间非法窑炉")
		batch, _ := repo.CreateBatch(kilnObj.ID, 1000)
		// 批次开始时间为 clock.Now()（2024-01-01T00:00:00Z），读数时间早于它
		body := []byte(`{"time":"2023-12-31T23:00:00Z","temperature":900}`)
		req := httptest.NewRequest(http.MethodPost, "/batches/"+batch.ID+"/readings", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("非法时间追加读数状态码 = %d, want %d; response=%s", w.Code, http.StatusBadRequest, w.Body.String())
		}
	})
}
