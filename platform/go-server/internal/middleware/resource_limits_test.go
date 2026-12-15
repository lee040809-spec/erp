package middleware

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"machining-erp/internal/drawings"
)

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestResourceLimitsBodies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ResourceLimits())
	r.POST("/body", func(c *gin.Context) {
		_, err := io.Copy(io.Discard, c.Request.Body)
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			c.Status(413)
			return
		}
		c.Status(200)
	})
	for _, declared := range []bool{true, false} {
		req := httptest.NewRequest("POST", "/body", io.LimitReader(zeroReader{}, RequestBodyLimit+1))
		if declared {
			req.ContentLength = RequestBodyLimit + 1
		} else {
			req.ContentLength = -1
		}
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Code != 413 {
			t.Fatalf("oversize declared=%v status=%d", declared, res.Code)
		}
	}
	res := httptest.NewRecorder()
	r.ServeHTTP(res, httptest.NewRequest("POST", "/body", strings.NewReader("small")))
	if res.Code != 200 {
		t.Fatal("limit did not recover")
	}
}

// Exercise the multipart overhead and file limit separately, without a database.
func TestDrawingUploadBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const path = "/api/platform/drawings"
	store := drawings.NewStorage(t.TempDir())
	r := gin.New()
	r.Use(ResourceLimits())
	r.POST(path, func(c *gin.Context) {
		file, header, err := c.Request.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		saved, err := store.Save(file, header.Filename)
		if err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		if saved.Size != header.Size {
			t.Fatal("file truncated")
		}
		c.Status(http.StatusNoContent)
	})
	for _, tc := range []struct {
		size int64
		want int
	}{
		{drawings.MaxFileSize, http.StatusNoContent},
		{drawings.MaxFileSize + 1, http.StatusRequestEntityTooLarge},
	} {
		var body bytes.Buffer
		body.Grow(int(tc.size) + 1024)
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("file", "boundary.pdf")
		if err != nil {
			t.Fatal(err)
		}
		pdf := io.MultiReader(strings.NewReader("%PDF-1.7\n"), zeroReader{})
		if _, err = io.CopyN(part, pdf, tc.size); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, &body)
		req.Header.Set("Content-Type", w.FormDataContentType())
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Code != tc.want {
			t.Fatalf("file size %d, got %d, want %d", tc.size, res.Code, tc.want)
		}
	}
}

func TestResourceLimitsConcurrentExcel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ResourceLimits())
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	done := make(chan struct{}, 2)
	r.POST("/import-excel", func(c *gin.Context) { entered <- struct{}{}; <-release; c.Status(200) })
	for i := 0; i < 2; i++ {
		go func() {
			r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/import-excel", nil))
			done <- struct{}{}
		}()
	}
	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("request did not enter")
		}
	}
	res := httptest.NewRecorder()
	r.ServeHTTP(res, httptest.NewRequest("POST", "/import-excel", nil))
	close(release)
	<-done
	<-done
	if res.Code != 503 || res.Header().Get("Retry-After") == "" {
		t.Fatal("concurrent spreadsheet limit failed")
	}
	res = httptest.NewRecorder()
	r.ServeHTTP(res, httptest.NewRequest("POST", "/import-excel", nil))
	if res.Code != 200 {
		t.Fatal("slot leaked")
	}
}
