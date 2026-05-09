package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// VNCStreamProxy proxies VNC TCP connection through WebSocket
// Browser WS -> Backend WS -> Agent WS -> local VNC TCP
func VNCStreamProxy(w http.ResponseWriter, r *http.Request, libvirt *LibvirtService) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, `{"error":"name parameter required"}`, http.StatusBadRequest)
		return
	}

	// Get VNC address
	host, port, err := libvirt.GetVNCAddress(name)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"failed to get VNC address: %s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	// Connect to local VNC TCP
	vncAddr := fmt.Sprintf("%s:%d", host, port)
	vncConn, err := net.DialTimeout("tcp", vncAddr, 10*time.Second)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"failed to connect to VNC: %s"}`, err.Error()), http.StatusBadGateway)
		return
	}
	defer vncConn.Close()

	// Upgrade to WebSocket
	wsConn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("VNC WebSocket upgrade failed: %v", err)
		return
	}
	defer wsConn.Close()

	log.Printf("VNC stream proxy: VM %s -> %s", name, vncAddr)

	done := make(chan struct{}, 2)

	// VNC TCP -> WebSocket
	go func() {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 32768)
		for {
			select {
			case <-done:
				return
			default:
			}
			vncConn.SetReadDeadline(time.Now().Add(5 * time.Second))
			n, err := vncConn.Read(buf)
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					continue
				}
				return
			}
			if err := wsConn.WriteMessage(websocket.BinaryMessage, buf[:n]); err != nil {
				return
			}
		}
	}()

	// WebSocket -> VNC TCP
	go func() {
		defer func() { done <- struct{}{} }()
		for {
			wsConn.SetReadDeadline(time.Now().Add(60 * time.Second))
			_, data, err := wsConn.ReadMessage()
			if err != nil {
				return
			}
			if _, err := vncConn.Write(data); err != nil {
				return
			}
		}
	}()

	<-done
	log.Printf("VNC stream closed: VM %s", name)
}
