package websocket

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kerberos-io/agent/machinery/src/capture"
	"github.com/kerberos-io/agent/machinery/src/log"
	"github.com/kerberos-io/agent/machinery/src/models"
	"github.com/kerberos-io/agent/machinery/src/packets"
	"github.com/kerberos-io/agent/machinery/src/utils"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Cho phép kết nối từ bất kỳ nguồn nào
	},
}

// Client đại diện cho một kết nối WebSocket
type Client struct {
	conn      *websocket.Conn
	send      chan []byte
	isClosing bool
}

// Server quản lý các kết nối WebSocket
type Server struct {
	clients    map[*Client]bool
	register   chan *Client
	unregister chan *Client
	broadcast  chan []byte
	mutex      sync.Mutex
}

// NewServer tạo một server WebSocket mới
func NewServer() *Server {
	return &Server{
		clients:    make(map[*Client]bool),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan []byte, 256),
	}
}

// Start khởi động WebSocket server
func (s *Server) Start() {
	for {
		select {
		case client := <-s.register:
			s.mutex.Lock()
			s.clients[client] = true
			s.mutex.Unlock()
			log.Log.Info("websocket: Client connected")
		case client := <-s.unregister:
			s.mutex.Lock()
			if _, ok := s.clients[client]; ok {
				delete(s.clients, client)
				close(client.send)
			}
			s.mutex.Unlock()
			log.Log.Info("websocket: Client disconnected")
		case message := <-s.broadcast:
			s.mutex.Lock()
			for client := range s.clients {
				if client.isClosing {
					continue
				}
				select {
				case client.send <- message:
				default:
					close(client.send)
					delete(s.clients, client)
				}
			}
			s.mutex.Unlock()
		}
	}
}

// ServeWs xử lý kết nối WebSocket từ client
func (s *Server) ServeWs(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Log.Error("websocket: Failed to upgrade connection: " + err.Error())
		return
	}

	client := &Client{
		conn:      conn,
		send:      make(chan []byte, 256),
		isClosing: false,
	}
	s.register <- client

	// Đọc tin nhắn từ client (có thể xử lý các lệnh từ client)
	go func() {
		defer func() {
			s.unregister <- client
			client.isClosing = true
			conn.Close()
		}()

		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					log.Log.Error("websocket: Error reading message: " + err.Error())
				}
				break
			}
			// Xử lý tin nhắn từ client nếu cần
			log.Log.Debug("websocket: Received message: " + string(message))
		}
	}()

	// Gửi tin nhắn đến client
	go func() {
		for {
			message, ok := <-client.send
			if !ok {
				conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			if err := w.Close(); err != nil {
				return
			}
		}
	}()
}

// HandleWebsocket xử lý và gửi keyframe qua WebSocket
func HandleWebsocket(ctx context.Context, cursor *packets.QueueCursor, configuration *models.Configuration, communication *models.Communication, server *Server, rtspClient capture.RTSPClient) {
	var err error = nil
	for err == nil {
		// Kiểm tra xem có client nào đang kết nối không
		server.mutex.Lock()
		clientCount := len(server.clients)
		server.mutex.Unlock()

		if clientCount == 0 {
			time.Sleep(1 * time.Second)
			continue // Không có client, không cần xử lý frame
		}

		// Lấy frame hiện tại
		frame, err := cursor.ReadPacket()
		if err != nil {
			continue
		}

		// Chỉ xử lý keyframe
		if !frame.IsKeyFrame {
			continue
		}

		// Chuyển đổi frame thành hình ảnh và mã hóa base64
		img, err := rtspClient.DecodePacket(frame)
		if err != nil {
			log.Log.Error("websocket: Failed to decode packet to image: " + err.Error())
			continue
		}
		log.Log.Info("websocket: Decoded frame successfully, broadcasting...")

		// Chuyển đổi hình ảnh thành bytes JPEG
		imgBytes, err := utils.ImageToBytes(&img)
		if err != nil {
			log.Log.Error("websocket: Failed to convert image to bytes: " + err.Error())
			continue
		}

		// Mã hóa base64
		base64Data := base64.StdEncoding.EncodeToString(imgBytes)

		// Tạo JSON đơn giản với dữ liệu base64
		jsonData := fmt.Sprintf(`{"type":"keyframe","data":"%s","timestamp":%d}`, base64Data, time.Now().Unix())

		// Gửi đến tất cả clients
		server.broadcast <- []byte(jsonData)
	}
}
