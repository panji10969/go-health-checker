package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// MockChecker adalah implementasi palsu dari checker interface
type MockChecker struct {
	// Variable ini akan di set sebelum pengujian
	ResponseStatus int
	ErrorToReturn error
}

// check mengimplementasikan method check dari checker interface
// ini tidak menghubungi internet, hanya mengembalikan response palsu
func (m *MockChecker) Check(url string) (*http.Response, error) {
	if m.ErrorToReturn != nil {
		return nil, m.ErrorToReturn
	}

	// membuat response palsu
	recorder := httptest.NewRecorder()
	recorder.WriteHeader(m.ResponseStatus)

	// response palsu harus ditutup
	return recorder.Result(), nil
}

func TestRunChecks(t *testing.T) {
	// skenario pengujian (table-driven test)
	tests := []struct {
		name string
		mockStatus int
		mockError error
		expectingMsg string // pesan status yang diharapkan
		inputServices []Service
	}{
		{
			name: "Success_200_Status",
			mockStatus: http.StatusOK, // 200 ok
			mockError: nil,
			expectingMsg: "UP (200)",
			inputServices: []Service{{Name: "Test Service 1", URL: "http://test1.com"}}, 
		},
		{
			name: "Failed_404_Status",
			mockStatus: http.StatusNotFound, // 404 not found
			mockError: nil,
			expectingMsg: "DOWN (404)",
			inputServices: []Service{{Name: "Test Service 2", URL: "http://test2.com"}},
		},
		{
			name: "Connection_Error",
			mockStatus: 0,
			mockError: fmt.Errorf("timeout connection"), // error koneksi simulsai
			expectingMsg: "DOWN: timeout connection",
			inputServices: []Service{{Name: "Test Service 3", URL: "http://test3.com"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func (t *testing.T)  {
			// 1. buat mock checker
			mockChecker := &MockChecker{
				ResponseStatus: tt.mockStatus,
				ErrorToReturn: tt.mockError,
			}

			// 2. menjalankan fungsi yang diuji
			// menggunakan MockChecker, bukan HTTPChecker asli
			results := runChecks(mockChecker, tt.inputServices)

			// 3. verifikasi hasil
			if len(results) != len(tt.inputServices) {
				t.Fatalf("expected %d result, got %d", len(tt.inputServices), len(results))
			}

			// periksa status yang dilaporkan
			if results[0].Status != tt.expectingMsg {
				t.Errorf("Expected status '%s', got '%s'", tt.expectingMsg, results[0].Status)
			}

			// memastikan latency tercatat
			if results[0].Latency == "" {
				t.Errorf("Expected latency to be recorded, go empty string")
			}
		})
	}
}

func TestHealthCheckHandler(t *testing.T) {
	// kunci : mock seluruh logika runChecks untuk test yang cepat

	// 1. buat mock checker untuk dikirim ke HealtCheckHandler
	mockChecker := &MockChecker{
		ResponseStatus: http.StatusOK,
		ErrorToReturn: nil,
	}

	// 2. mock global variable service supaya tidak menggunakan daftar services yang asli
	// simpan yang asli dan kembalikan setelah test selesai
	originalServices := services
	defer func() { services = originalServices}()

	// menggunakan daftar service yang lebih kecil dan terkontrol
	services = []Service{
		{Name: "Mock Service", URL: "http://mock.com"},
	}

	// 3. buat request palsu (GET /healt)
	req, err := http.NewRequest("GET", "/health", nil)
	if err != nil {
		t.Fatal(err)
	}

	// 4. Buat Response Recorder
	rr := httptest.NewRecorder()

	// mengubah HealthCheckHandler agar menerima checker interface
	// untuk saat ini, memanggil HealthCheckHandler(rr, req)
	handleHealthCheck(rr, req, mockChecker)

	// 5. Verifikasi kode status
	if status := rr.Code; status != http.StatusOK {
		t.Errorf("Handler mengembalikan status code %v, seharusnya %v", status, http.StatusOK)
	}

	// 6. Verifikasi Content Type
	expectedContentType := "application/json"
	if ct := rr.Header().Get("Content-Type"); ct != expectedContentType {
		t.Errorf("Expected Content-Type %s, got %s", expectedContentType, ct)
	}

	// 7. verifikasi isi json
	var results []HealthStatus
	err = json.Unmarshal(rr.Body.Bytes(), &results)
	if err != nil{
		t.Fatalf("Gagal unmarshal response JSON: %v", err)
	}

	if len(results) != 1 {
		t.Errorf("Expected 1 result, got %d", len(results))
	}

	// verifikasi bahwa status yang dikembalikan adalah status yang di-mock (UP 200)
	if results[0].Status != "UP (200)" {
		t.Errorf("Expected sttaus UP (200), got %s", results[0].Status)
	}
}