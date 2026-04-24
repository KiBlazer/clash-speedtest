package measure

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRunnerHTTPAndDownloadTargets(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/download" {
			w.Write([]byte("hello world"))
			return
		}
		w.WriteHeader(http.StatusTeapot)
	}))
	defer target.Close()

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp, err := http.DefaultTransport.RoundTrip(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for k, values := range resp.Header {
			for _, value := range values {
				w.Header().Add(k, value)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxy.Close()

	results, err := (Runner{ProxyURL: proxy.URL}).Run(context.Background(), []Target{
		{Name: "http", Kind: "http", URL: target.URL, Timeout: time.Second, ExpectStatus: []int{http.StatusTeapot}},
		{Name: "download", Kind: "download", URL: target.URL + "/download", Timeout: time.Second, ExpectStatus: []int{200}},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !results[0].Success {
		t.Fatalf("http result = %#v", results[0])
	}
	if !results[1].Success || results[1].Bytes != 11 || results[1].BytesPerSec <= 0 {
		t.Fatalf("download result = %#v", results[1])
	}
}

func TestUnexpectedStatusFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	results, err := (Runner{ProxyURL: server.URL}).Run(context.Background(), []Target{
		{Name: "http", Kind: "http", URL: server.URL, Timeout: time.Second, ExpectStatus: []int{200}},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if results[0].Success || results[0].Error == "" {
		t.Fatalf("result = %#v", results[0])
	}
}

func TestInvalidProxyURL(t *testing.T) {
	_, err := (Runner{ProxyURL: "http://[::1"}).Run(context.Background(), nil)
	if err == nil {
		t.Fatalf("expected error")
	}
}
