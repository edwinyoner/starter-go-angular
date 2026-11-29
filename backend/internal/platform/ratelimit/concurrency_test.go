package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestConcurrency(t *testing.T) {
	gin.SetMode(gin.TestMode)
	release := make(chan struct{})
	r := gin.New()
	r.POST("/login", Concurrency(2, 50*time.Millisecond), func(c *gin.Context) {
		<-release
		c.Status(http.StatusOK)
	})
	do := func() int {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/login", nil))
		return w.Code
	}

	// Dos ocupan los lugares; la tercera espera y recibe 503.
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); codes[i] = do() }()
	}
	time.Sleep(20 * time.Millisecond)
	assert.Equal(t, http.StatusServiceUnavailable, do(), "sin lugar: 503")

	close(release)
	wg.Wait()
	assert.Equal(t, []int{200, 200}, codes)
	assert.Equal(t, http.StatusOK, do(), "liberados los lugares, vuelve a atender")
}

func TestMiddlewareByIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(New(2, time.Minute).MiddlewareByIP())
	r.GET("/a", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/b", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })
	get := func(p string) int {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		return w.Code
	}
	assert.Equal(t, 200, get("/a"))
	assert.Equal(t, 200, get("/b"))
	assert.Equal(t, 429, get("/a"), "el cupo es por IP, no por ruta")
	assert.Equal(t, 200, get("/health"), "las sondas no cuentan")
}
