package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

func main() {
	http.HandleFunc("/health", HealthCheckerHandlerWrapper)

	log.Println("Health Check API running on http://localhost:8080/health")
	// menggunakan http.ListenAndServe bawaan go karena routingnya sederhana
	log.Fatal(http.ListenAndServe(":8080", nil))
}

// service merepresentasikan layanan yang akan di monitor
type Service struct {
	Name string
	URL string
}

// healthStatus merepresentasikan hasil pengecekan status dari satu layanan
type HealthStatus struct {
	Name string `json:"service_name"`
	URL string `json:"url"`
	Status string `json:"status"`
	Latency string `json:"latency"` // waktu respon
}

// daftar layanan yang akan di monitor
var services = []Service {
	{Name: "Google Search", URL: "https://www.google.com"},
	{Name: "Golang Official", URL: "https://golang.org"},
	{Name: "Broken API", URL: "https://this-url-will-fail-on-purpose.com"},
	{Name: "Example Domain", URL: "https://example.com"},
}

// kontrak untuk memeriksa status sebuah URL
// memungkinkan untuk "mock" http.Client saat pengujian
type Checker interface {
	Check(url string) (*http.Response, error)
}

// HTTPChecker untuk implementasi nyata dari checker, menggunakan http.Client
type HTTPChecker struct {
	Client *http.Client
}

// check mengimplementasikan method check dari checker interface
func (h *HTTPChecker) Check(url string) (*http.Response, error) {
	// menggunakan head method supaya lebih cepat dan hanya status code
	req, err := http.NewRequest("HEAD", url, nil)
	if err != nil {
		return nil, err
	}
	return h.Client.Do(req)
}

// runChecks menjalankan pemeriksaan kesehatan untuk smeua layanan secara konkuren
func runChecks(checker Checker, services []Service) []HealthStatus {
	var wg sync.WaitGroup
	// channel untuk mengirim hasil dari setiap goroutine ke fungsi utama
	resultChannel := make(chan HealthStatus, len(services))

	for _, svc := range services {
		wg.Add(1)

		// launch goroutine untuk setiap layanan
		go func (s Service)  {
			defer wg.Done()

			// mengukur latency
			start := time.Now()
			resp, err := checker.Check(s.URL)
			elapsed := time.Since(start)

			status := HealthStatus {
				Name: s.Name,
				URL: s.URL,
				Latency: elapsed.String(),
			}

			if err != nil {
				// error jika koneksi gagal
				status.Status = fmt.Sprintf("DOWN: %v", err.Error())
			} else {
				defer resp.Body.Close()

				//status code 2xx dianggap UP
				if resp.StatusCode >= 200 && resp.StatusCode < 300 {
					status.Status = fmt.Sprintf("UP (%d)", resp.StatusCode)
				} else {
					status.Status = fmt.Sprintf("DOWN (%d)", resp.StatusCode)
				}
			}

			// mengirim hasil ke channel
			resultChannel <- status
		}(svc)
	}
	
	// WaitGroup: menunggu semua goroutine selesai
	wg.Wait()

	// menutup channel setelah semua goroutin selesai
	close(resultChannel)

	// mengumpulkan semua hasil dari channel
	var finalResults []HealthStatus
	for result := range resultChannel {
		finalResults = append(finalResults, result)
	}

	return finalResults
}

// HealthCheckerHandlerWrapper adalah fungsi yang di panggil oleh server http
func HealthCheckerHandlerWrapper(w http.ResponseWriter, r *http.Request) {
	// setup checker (dengan timeout)
	checker := &HTTPChecker{
		Client: &http.Client{Timeout: 10 * time.Second},
	}
	// panggil core logic
	handleHealthCheck(w, r, checker)
}

// handHealthCheck adalah core logic yang menerima interface Check
func handleHealthCheck(w http.ResponseWriter, r *http.Request, checker Checker) {
	// 1. menjalankan pengecekan
	results := runChecks(checker, services)

	// 2. Respon JSON
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(results)
}