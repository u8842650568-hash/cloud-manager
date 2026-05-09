package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// PrometheusService Prometheus 服务
type PrometheusService struct {
	addr string
	client *http.Client
}

// NewPrometheusService 创建 Prometheus 服务
func NewPrometheusService(addr string) *PrometheusService {
	return &PrometheusService{
		addr: addr,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// QueryResult Prometheus 查询结果
type QueryResult struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []interface{}     `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// RangeQueryResult Prometheus 范围查询结果
type RangeQueryResult struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Values [][]interface{}  `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

// Query 执行即时查询
func (s *PrometheusService) Query(query string, time time.Time) (*QueryResult, error) {
	u, err := url.Parse(s.addr + "/api/v1/query")
	if err != nil {
		return nil, fmt.Errorf("failed to parse URL: %w", err)
	}

	q := u.Query()
	q.Set("query", query)
	if !time.IsZero() {
		q.Set("time", fmt.Sprintf("%d", time.Unix()))
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Prometheus API returned status %d: %s", resp.StatusCode, string(body))
	}

	var result QueryResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &result, nil
}

// QueryRange 执行范围查询
func (s *PrometheusService) QueryRange(query string, start, end time.Time, step time.Duration) (*RangeQueryResult, error) {
	u, err := url.Parse(s.addr + "/api/v1/query_range")
	if err != nil {
		return nil, fmt.Errorf("failed to parse URL: %w", err)
	}

	q := u.Query()
	q.Set("query", query)
	q.Set("start", fmt.Sprintf("%d", start.Unix()))
	q.Set("end", fmt.Sprintf("%d", end.Unix()))
	q.Set("step", fmt.Sprintf("%ds", int64(step.Seconds())))
	u.RawQuery = q.Encode()

	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Prometheus API returned status %d: %s", resp.StatusCode, string(body))
	}

	var result RangeQueryResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &result, nil
}

// GetAlerts 获取当前告警
func (s *PrometheusService) GetAlerts() ([]map[string]interface{}, error) {
	u := s.addr + "/api/v1/alerts"

	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Prometheus API returned status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Status string `json:"status"`
		Data   struct {
			Alerts []map[string]interface{} `json:"alerts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return result.Data.Alerts, nil
}

// GetTargets 获取所有 targets
func (s *PrometheusService) GetTargets() ([]map[string]interface{}, error) {
	u := s.addr + "/api/v1/targets"

	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Prometheus API returned status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Status string `json:"status"`
		Data   struct {
			ActiveTargets []map[string]interface{} `json:"activeTargets"`
			DroppedTargets []map[string]interface{} `json:"droppedTargets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	targets := append(result.Data.ActiveTargets, result.Data.DroppedTargets...)
	return targets, nil
}

// QueryMetrics 查询指标值（简化版）
func (s *PrometheusService) QueryMetrics(query string) (map[string]float64, error) {
	result, err := s.Query(query, time.Now())
	if err != nil {
		return nil, err
	}

	metrics := make(map[string]float64)
	for _, item := range result.Data.Result {
		// 构建标签键
		key := item.Metric["__name__"]
		for k, v := range item.Metric {
			if k != "__name__" {
				key += fmt.Sprintf("%s=%s", k, v)
			}
		}

		// 解析值
		if len(item.Value) >= 2 {
			if valStr, ok := item.Value[1].(string); ok {
				var val float64
				if _, err := fmt.Sscanf(valStr, "%f", &val); err == nil {
					metrics[key] = val
				}
			}
		}
	}

	return metrics, nil
}
