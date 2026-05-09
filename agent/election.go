package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// ElectionService manages leader election via Consul
type ElectionService struct {
	consulAddr string
	lockKey    string
	nodeName   string
	enabled    bool
	isLeader   atomic.Bool
	sessionID  string
	client     *http.Client
}

// NewElectionService creates a new election service
func NewElectionService(cfg *Config) *ElectionService {
	return &ElectionService{
		consulAddr: cfg.Election.ConsulAddr,
		lockKey:    cfg.Election.LockKey,
		nodeName:   cfg.NodeName,
		enabled:    cfg.Election.Enabled,
		client:     &http.Client{Timeout: 5 * time.Second},
	}
}

// Run starts the election loop
func (e *ElectionService) Run(done <-chan struct{}) {
	if !e.enabled {
		e.isLeader.Store(true)
		log.Printf("Election disabled, assuming leader")
		return
	}

	for {
		select {
		case <-done:
			e.release()
			return
		default:
		}

		acquired, err := e.tryAcquire()
		if err != nil {
			log.Printf("Election: acquire failed: %v", err)
			e.isLeader.Store(false)
			time.Sleep(5 * time.Second)
			continue
		}

		if acquired {
			e.isLeader.Store(true)
			log.Printf("Election: %s is LEADER", e.nodeName)
			if !e.renewLoop(done) {
				e.isLeader.Store(false)
				log.Printf("Election: lost leadership")
			}
		} else {
			e.isLeader.Store(false)
			log.Printf("Election: %s is BACKUP, waiting...", e.nodeName)
			e.waitForLeadership(done)
		}
	}
}

// IsLeader returns whether this agent is the leader
func (e *ElectionService) IsLeader() bool {
	return e.isLeader.Load()
}

func (e *ElectionService) tryAcquire() (bool, error) {
	// 1. Create Consul session
	sessionJSON := `{"Name":"cloud-agent","TTL":"15s","Behavior":"delete"}`
	req, err := http.NewRequest("PUT", "http://"+e.consulAddr+"/v1/session/create", strings.NewReader(sessionJSON))
	if err != nil {
		return false, fmt.Errorf("create session request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("create session: %w", err)
	}
	defer resp.Body.Close()

	var sessionResp struct {
		ID string `json:"ID"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&sessionResp); err != nil {
		return false, fmt.Errorf("decode session: %w", err)
	}
	e.sessionID = sessionResp.ID

	// 2. Try to acquire KV lock
	acquireURL := fmt.Sprintf("http://%s/v1/kv/%s?acquire=%s", e.consulAddr, e.lockKey, e.sessionID)
	req, err = http.NewRequest("PUT", acquireURL, strings.NewReader(e.nodeName))
	if err != nil {
		return false, fmt.Errorf("acquire lock request: %w", err)
	}

	resp, err = e.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("acquire lock: %w", err)
	}
	defer resp.Body.Close()

	var result bool
	json.NewDecoder(resp.Body).Decode(&result)
	return result, nil
}

func (e *ElectionService) renewLoop(done <-chan struct{}) bool {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// Renew session
			url := fmt.Sprintf("http://%s/v1/session/renew/%s", e.consulAddr, e.sessionID)
			req, err := http.NewRequest("PUT", url, nil)
			if err != nil {
				return false
			}
			resp, err := e.client.Do(req)
			if err != nil {
				return false
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			if resp.StatusCode != 200 || strings.TrimSpace(string(body)) == "null" || strings.TrimSpace(string(body)) == "" {
				return false
			}

			// Verify we still hold the lock
			kvURL := fmt.Sprintf("http://%s/v1/kv/%s?raw", e.consulAddr, e.lockKey)
			resp, err = e.client.Get(kvURL)
			if err != nil {
				return false
			}
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()

			if strings.TrimSpace(string(body)) != e.nodeName {
				return false
			}
		case <-done:
			e.release()
			return false
		}
	}
}

func (e *ElectionService) waitForLeadership(done <-chan struct{}) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			url := fmt.Sprintf("http://%s/v1/kv/%s", e.consulAddr, e.lockKey)
			resp, err := e.client.Get(url)
			if err != nil {
				continue
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			s := strings.TrimSpace(string(body))
			if s == "null" || s == "[]" || s == "" {
				return // No leader, try to acquire
			}
		case <-done:
			return
		}
	}
}

func (e *ElectionService) release() {
	if e.sessionID != "" {
		url := fmt.Sprintf("http://%s/v1/session/destroy/%s", e.consulAddr, e.sessionID)
		req, _ := http.NewRequest("PUT", url, nil)
		e.client.Do(req)
		e.sessionID = ""
	}
}
