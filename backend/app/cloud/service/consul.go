package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/consul/api"
)

// ConsulService Consul 服务
type ConsulService struct {
	client *api.Client
}

// NewConsulService 创建 Consul 服务
func NewConsulService(addr string) (*ConsulService, error) {
	conf := api.DefaultConfig()
	conf.Address = addr

	client, err := api.NewClient(conf)
	if err != nil {
		return nil, fmt.Errorf("failed to create Consul client: %w", err)
	}

	return &ConsulService{client: client}, nil
}

// GetServices 获取所有服务
func (s *ConsulService) GetServices() (map[string][]string, error) {
	// 获取所有服务名称
	services, _, err := s.client.Catalog().Services(&api.QueryOptions{})
	if err != nil {
		return nil, err
	}

	result := make(map[string][]string)
	for name, _ := range services {
		// 获取每个服务的实例
		serviceEntries, _, err := s.client.Health().Service(name, "", true, &api.QueryOptions{})
		if err != nil {
			continue
		}

		instances := []string{}
		for _, entry := range serviceEntries {
			if entry.Service != nil {
				addr := entry.Service.Address
				if addr == "" {
					addr = entry.Node.Address
				}
				instances = append(instances, fmt.Sprintf("%s:%d", addr, entry.Service.Port))
			}
		}

		if len(instances) > 0 {
			result[name] = instances
		}
	}

	return result, nil
}

// GetService 获取服务详情
func (s *ConsulService) GetService(serviceName string) ([]*api.ServiceEntry, string, error) {
	services, _, err := s.client.Health().Service(serviceName, "", true, &api.QueryOptions{})
	if err != nil {
		return nil, "", err
	}

	if len(services) == 0 {
		return nil, "", errors.New("service not found")
	}

	return services, services[0].Service.Service, nil
}

// GetServiceHealth 获取服务健康状态
func (s *ConsulService) GetServiceHealth(serviceName string) (string, error) {
	checks, _, err := s.client.Health().Checks(serviceName, &api.QueryOptions{})
	if err != nil {
		return "", err
	}

	passing := 0
	critical := 0
	for _, check := range checks {
		if check.Status == "passing" {
			passing++
		} else if check.Status == "critical" {
			critical++
		}
	}

	if critical > 0 {
		return "critical", nil
	} else if passing > 0 {
		return "passing", nil
	}
	return "unknown", nil
}

// KVPut 写入 KV 数据
func (s *ConsulService) KVPut(key, value string) error {
	kv := s.client.KV()
	pair := &api.KVPair{Key: key, Value: []byte(value)}
	_, err := kv.Put(pair, nil)
	return err
}

// KVGet 获取 KV 数据
func (s *ConsulService) KVGet(key string) (string, error) {
	kv := s.client.KV()
	pair, _, err := kv.Get(key, nil)
	if err != nil {
		return "", err
	}

	if pair == nil {
		return "", nil
	}

	return string(pair.Value), nil
}

// KVList 列出 KV 数据
func (s *ConsulService) KVList(prefix string) ([]*api.KVPair, error) {
	kv := s.client.KV()
	pairs, _, err := kv.List(prefix, nil)
	if err != nil {
		return nil, err
	}

	return pairs, nil
}

// KVDelete 删除 KV 数据
func (s *ConsulService) KVDelete(key string) error {
	kv := s.client.KV()
	_, err := kv.Delete(key, nil)
	return err
}

// RegisterService 注册服务
func (s *ConsulService) RegisterService(serviceID, serviceName, address string, port int,
	tags []string, checkInterval time.Duration) error {

	registration := &api.AgentServiceRegistration{
		ID:      serviceID,
		Name:    serviceName,
		Address: address,
		Port:    port,
		Check: &api.AgentServiceCheck{
			GRPC:     fmt.Sprintf("%s:%d", address, port),
			Interval: fmt.Sprintf("%ds", int64(checkInterval.Seconds())),
			Timeout:  "10s",
			Status:   "passing",
		},
		Tags:    tags,
	}

	return s.client.Agent().ServiceRegister(registration)
}

// DeregisterService 注销服务
func (s *ConsulService) DeregisterService(serviceID string) error {
	return s.client.Agent().ServiceDeregister(serviceID)
}

// GetAgentInfo 获取 Agent 信息
func (s *ConsulService) GetAgentInfo() (map[string]interface{}, error) {
	info, err := s.client.Agent().Self()
	if err != nil {
		return nil, err
	}

	result := make(map[string]interface{})
	if memberInfo, ok := info["Member"]; ok {
		// memberInfo is map[string]interface{}
		// Agent.Self() returns map[string]map[string]interface{}
		// So info["Member"] is map[string]interface{}
		result["ID"] = memberInfo["ID"]
		result["Name"] = memberInfo["Name"]
		result["Addr"] = memberInfo["Addr"]
	}

	if servicesInfo, ok := info["Services"]; ok {
		result["Services"] = servicesInfo
	}

	return result, nil
}
