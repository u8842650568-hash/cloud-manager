package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// ClockService synchronizes time with the backend
type ClockService struct {
	backendURL string
	client     *http.Client
	offset     atomic.Int64 // nanoseconds
}

// NewClockService creates a new clock service
func NewClockService(cfg *Config) *ClockService {
	client := &http.Client{Timeout: 5 * time.Second}
	// Use custom TLS config if certs are configured
	if cfg.Backend.CACert != "" {
		tlsConfig := &tls.Config{}
		if caCert, err := os.ReadFile(cfg.Backend.CACert); err == nil {
			pool := x509.NewCertPool()
			pool.AppendCertsFromPEM(caCert)
			tlsConfig.RootCAs = pool
		}
		if cfg.Backend.CertFile != "" && cfg.Backend.KeyFile != "" {
			if cert, err := tls.LoadX509KeyPair(cfg.Backend.CertFile, cfg.Backend.KeyFile); err == nil {
				tlsConfig.Certificates = []tls.Certificate{cert}
			}
		}
		client.Transport = &http.Transport{TLSClientConfig: tlsConfig}
	}
	return &ClockService{
		backendURL: cfg.Backend.URL,
		client:     client,
	}
}

// Run starts the clock sync loop
func (c *ClockService) Run(done <-chan struct{}) {
	c.sync() // initial sync
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			c.sync()
		case <-done:
			return
		}
	}
}

// Now returns the corrected time
func (c *ClockService) Now() time.Time {
	offset := time.Duration(c.offset.Load())
	return time.Now().Add(offset)
}

func (c *ClockService) sync() {
	url := c.backendURL + "/api/v1/agent/time"
	t1 := time.Now()
	resp, err := c.client.Get(url)
	if err != nil {
		log.Printf("Clock sync failed: %v", err)
		return
	}
	defer resp.Body.Close()
	t3 := time.Now()

	var result struct {
		Timestamp int64 `json:"timestamp"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		log.Printf("Clock sync decode failed: %v", err)
		return
	}

	t2 := time.Unix(0, result.Timestamp)
	rtt := t3.Sub(t1)
	estimatedOneWay := rtt / 2
	offset := t2.Sub(t1.Add(estimatedOneWay))
	c.offset.Store(int64(offset))
	log.Printf("Clock sync: offset=%v rtt=%v", offset, rtt)
}
