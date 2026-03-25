package aibox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	pb "github.com/kerberos-io/agent/machinery/aiot/v2/manager"
	"github.com/kerberos-io/agent/machinery/src/log"
	"github.com/kerberos-io/agent/machinery/src/models"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// EventChannel là channel toàn cục để truyền các sự kiện AI giữa các component
var EventChannel = make(chan AIEvent, 10000) // buffer 100 sự kiện

// CommandChannel là channel toàn cục để truyền các lệnh từ manager đến các component
var CommandChannel = make(chan Command, 10000) // buffer 100 lệnh

// ManagerClient là struct chứa các thông tin kết nối đến Manager server
type ManagerClient struct {
	serverAddr string
	conn       *grpc.ClientConn
	client     pb.ManagerServiceClient
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.Mutex
	connected  bool
}

// NewManagerClient tạo một client mới để kết nối đến Manager server
func NewManagerClient(serverAddr string) *ManagerClient {
	ctx, cancel := context.WithCancel(context.Background())
	return &ManagerClient{
		serverAddr: serverAddr,
		ctx:        ctx,
		cancel:     cancel,
		connected:  false,
	}
}

// Connect thiết lập kết nối đến Manager server
func (m *ManagerClient) Connect() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.connected {
		return nil
	}

	// Thiết lập kết nối gRPC không bảo mật
	conn, err := grpc.Dial(m.serverAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}

	m.conn = conn
	m.client = pb.NewManagerServiceClient(conn)
	m.connected = true
	return nil
}

// Close đóng kết nối đến Manager server
func (m *ManagerClient) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.connected {
		return
	}

	m.cancel()
	if m.conn != nil {
		m.conn.Close()
	}
	m.connected = false
	// log.Println("Đã đóng kết nối đến Manager server")
}

// StartManagerToAgentStream bắt đầu nhận bản tin từ Manager server
// messageHandler là hàm callback xử lý bản tin nhận được
func (m *ManagerClient) StartManagerToAgentStream(agent string, messageHandler func(message string)) error {
	if !m.connected {
		if err := m.Connect(); err != nil {
			return err
		}
	}

	agentReg := &pb.AgentRegistration{
		AgentId: agent,
	}

	stream, err := m.client.ManagerToAgent(m.ctx, agentReg)
	if err != nil {
		return err
	}

	go func() {
		for {
			select {
			case <-m.ctx.Done():
				return
			default:
				resp, err := stream.Recv()
				if err == io.EOF {
					log.Log.Info("Kết nối ManagerToAgent đã kết thúc")
					return
				}
				if err != nil {
					log.Log.Info("Lỗi khi nhận bản tin từ Manager: " + err.Error())
					// Thử kết nối lại sau một khoảng thời gian
					time.Sleep(5 * time.Second)
					stream, err = m.client.ManagerToAgent(m.ctx, agentReg)
					if err != nil {
						log.Log.Info("Không thể kết nối lại: " + err.Error())
						continue
					}
					continue
				}

				// Gọi hàm xử lý bản tin
				if messageHandler != nil {
					messageHandler(resp.Data)
				}
			}
		}
	}()

	return nil
}

// SendMessageToManager gửi một bản tin đến Manager server
func (m *ManagerClient) SendMessageToManager(message string) error {
	if !m.connected {
		if err := m.Connect(); err != nil {
			return err
		}
	}

	// Tạo stream để gửi bản tin
	stream, err := m.client.AgentToManager(m.ctx)
	if err != nil {
		return err
	}

	// Gửi bản tin
	if err := stream.Send(&pb.Message{Data: message}); err != nil {
		return err
	}

	// Đóng stream và nhận phản hồi
	_, err = stream.CloseAndRecv()
	return err
}

// StartAgentToManagerStream bắt đầu một stream liên tục để gửi bản tin đến Manager
// Hàm này hữu ích khi cần gửi nhiều bản tin liên tục
func (m *ManagerClient) StartAgentToManagerStream() (func(string) error, error) {
	if !m.connected {
		if err := m.Connect(); err != nil {
			return nil, err
		}
	}

	stream, err := m.client.AgentToManager(m.ctx)
	if err != nil {
		return nil, err
	}

	// Trả về một hàm để gửi bản tin qua stream đã được thiết lập
	sendFunc := func(message string) error {
		return stream.Send(&pb.Message{Data: message})
	}

	// Chạy một goroutine để đóng stream khi context bị hủy
	go func() {
		<-m.ctx.Done()
		stream.CloseAndRecv()
	}()

	return sendFunc, nil
}

func Manage(configuration *models.Configuration) {
	// Tạo client kết nối đến Manager server
	serverAddr := configuration.Config.AIBox.Manager.IP + ":" + fmt.Sprint(configuration.Config.AIBox.Manager.Port)
	managerClient := NewManagerClient(serverAddr)
	defer managerClient.Close()

	// Kết nối đến server
	if err := managerClient.Connect(); err != nil {
		log.Log.Info("Không thể kết nối đến Manager server: " + err.Error())
		return
	}

	// Bắt đầu nhận bản tin từ Manager
	err := managerClient.StartManagerToAgentStream(configuration.Config.AIBox.AgentId, func(message string) {
		log.Log.Info("Nhận được bản tin từ Manager: " + message)

		var mqttMessage models.Request
		err := json.Unmarshal([]byte(message), &mqttMessage)
		if err != nil {
			log.Log.Info("Lỗi khi unmarshal bản tin: " + err.Error())
			return
		}

		// Xử lý bản tin sau khi đã unmarshal thành công
		// log.Log.Info("Đã nhận bản tin cho device: %s, action: %s, timestamp: %d",
		// 	mqttMessage.CamID, mqttMessage.Action, mqttMessage.Timestamp)

		switch mqttMessage.Object {
		case models.ObjectTypeCamera: /* manager processed */
		case models.ObjectTypeZone:
			{
				log.Log.Info("Cập nhật zone")
				// Tạo lệnh cập nhật zone và đẩy vào CommandChannel
				zoneCmd := Command{
					Command: string(models.ObjectTypeZone),
					ID:      mqttMessage.CamID,
					Param:   message, // Truyền toàn bộ message để xử lý chi tiết sau
					Class:   "ZoneProcessor",
				}
				// Gửi command vào channel
				select {
				case CommandChannel <- zoneCmd:
					// log.Log.Info("Đã gửi lệnh cập nhật zone cho camera %s param %v", mqttMessage.CamID, message)
				default:
					log.Log.Info("CommandChannel đầy, không thể gửi lệnh cập nhật zone")
				}
			}
		case models.ObjectTypeModel:
			{
				log.Log.Info("Cập nhật tham số model")
				// Tạo lệnh cập nhật model và đẩy vào CommandChannel
				modelCmd := Command{
					Command: string(models.ObjectTypeModel),
					ID:      mqttMessage.CamID,
					Param:   message, // Truyền toàn bộ message để xử lý chi tiết sau
					Class:   "ModelProcessor",
				}
				// Gửi command vào channel
				select {
				case CommandChannel <- modelCmd:
					log.Log.Info("Đã gửi lệnh cập nhật model cho camera " + mqttMessage.CamID)
				default:
					log.Log.Info("CommandChannel đầy, không thể gửi lệnh cập nhật model")
				}
			}
		default:
			switch strings.ToLower(string(mqttMessage.Action)) {
			case string(models.ActionLiveview):
				log.Log.Info("Nhận được bản tin liveview status: " + string(mqttMessage.LiveView.Status))
				switch strings.ToLower(string(mqttMessage.LiveView.Status)) {
				case "start":
					configuration.Config.RealtimeProcessing = "true"
					configuration.Config.AIBox.RequestId = mqttMessage.RequestID
				case "stop":
					log.Log.Info("******************* stop liveview")
					configuration.Config.RealtimeProcessing = "false"
				default:
					log.Log.Info("Invalid action " + string(mqttMessage.LiveView.Status))
				}
			case "command":
				// Xử lý bản tin command
				log.Log.Info("Nhận được lệnh cho device: " + mqttMessage.CamID)
				// Tạo command từ message và đẩy vào CommandChannel
				cmd := Command{
					Command: "custom",
					ID:      mqttMessage.CamID,
					Param:   message,
					Class:   "CommandProcessor",
				}
				// Gửi command vào channel
				select {
				case CommandChannel <- cmd:
					log.Log.Info("Đã gửi lệnh cho camera " + mqttMessage.CamID)
				default:
					log.Log.Info("CommandChannel đầy, không thể gửi lệnh")
				}
			default:
				log.Log.Info("Nhận được bản tin không xác định action: " + string(mqttMessage.Action))
			}
		}
	})
	if err != nil {
		log.Log.Info("Lỗi khi bắt đầu stream ManagerToAgent: " + err.Error())
		return
	} else {
		log.Log.Info("Manager connected: " + serverAddr)
	}

	// Gửi một bản tin đến Manager
	// if err := managerClient.SendMessageToManager(`{"type": "status", "status": "online"}`); err != nil {
	// 	log.Printf("Lỗi khi gửi bản tin đến Manager: %v", err)
	// }

	// Hoặc bắt đầu một stream để gửi nhiều bản tin
	sendMessage, err := managerClient.StartAgentToManagerStream()
	if err != nil {
		log.Log.Info("Lỗi khi bắt đầu stream AgentToManager: " + err.Error())
		return
	}

	// Lắng nghe các sự kiện AI từ channel và gửi qua gRPC
	go func() {
		for event := range EventChannel {
			// Chuyển đổi sự kiện thành JSON
			e, err := json.Marshal(event)
			if err != nil {
				log.Log.Info("Lỗi khi chuyển đổi sự kiện thành JSON: " + err.Error())
				continue
			}
			message := string(e)

			// Gửi sự kiện qua stream gRPC
			log.Log.Info("Đang gửi sự kiện AI đến Manager: " + message)
			if err := sendMessage(message); err != nil {
				log.Log.Info("Lỗi khi gửi sự kiện AI đến Manager: " + err.Error())
			} else {
				// log.Printf("Đã gửi sự kiện AI đến Manager: %s", message)
			}
		}
	}()

	// Giữ chương trình chạy
	select {}
}
