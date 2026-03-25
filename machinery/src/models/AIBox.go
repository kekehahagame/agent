package models

import "time"

// The message structure which is used to send over
// and receive messages from the MQTT broker

type Request struct {
	SchemaVersion string      `json:"schema_version,omitempty"` // Phiên bản schema để Hub/VMS biết format
	RequestID     string      `json:"request_id,omitempty"`     // ID duy nhất cho mỗi yêu cầu, dùng để idempotent
	HubID         string      `json:"hub_id,omitempty"`         // Định danh AI Box (Hub) nhận lệnh
	CamID         string      `json:"cam_id,omitempty"`         // Required, identifier of the camera
	Timestamp     int64       `json:"timestamp,omitempty"`      // Thời gian gửi lệnh (ISO8601)
	Action        ActionType  `json:"action,omitempty"`         // Loại thao tác: "add" | "update" | "delete"
	Object        ObjectType  `json:"object,omitempty"`
	LiveView      *LiveView   `json:"live_view,omitempty"`
	Camera        *CameraInfo `json:"camera,omitempty"` // Thông tin camera áp dụng cho mọi action
	Zones         []Zone      `json:"zones,omitempty"`  // Danh sách zone thao tác
	Model         *Config     `json:"model,omitempty"`  // Thông tin cấu hình AI model
	Image         string      `json:"image,omitempty"`
}

type ObjectType string

const (
	ObjectTypeCamera ObjectType = "camera"
	ObjectTypeZone   ObjectType = "zone"
	ObjectTypeModel  ObjectType = "model" // Thêm loại đối tượng model
)

// ResultType định nghĩa các loại kết quả phản hồi
type ResultType string

const (
	ResultOK    ResultType = "ok"
	ResultError ResultType = "error"
)

// ErrorCode định nghĩa các mã lỗi có thể có
type ErrorCode string

const (
	ErrorNotFound  ErrorCode = "NOT_FOUND"
	ErrorBadParams ErrorCode = "BAD_PARAMS"
	ErrorInternal  ErrorCode = "INTERNAL_ERROR"
	ErrorTimeout   ErrorCode = "TIMEOUT"
	ErrorAuth      ErrorCode = "AUTH_ERROR"
)

// Response chứa thông tin phản hồi từ Hub
type Response struct {
	SchemaVersion string     `json:"schema_version"`       // (Bắt buộc) Phiên bản schema
	RequestID     string     `json:"request_id"`           // (Bắt buộc) Giống hệt request để đối soát/idempotent
	HubID         string     `json:"hub_id"`               // (Bắt buộc) ID Hub xử lý
	Timestamp     time.Time  `json:"ts"`                   // (Bắt buộc) Thời điểm Hub phản hồi
	Action        string     `json:"action"`               // (Bắt buộc) "add" | "update" | "delete"
	CameraID      string     `json:"cam_id"`               // (Bắt buộc) Camera áp dụng
	Result        ResultType `json:"result"`               // (Bắt buộc) "ok" | "error"
	ErrorCode     *ErrorCode `json:"error_code,omitempty"` // (Tùy chọn) Mã lỗi máy đọc được
	Message       string     `json:"message,omitempty"`    // (Tùy chọn) Mô tả ngắn gọn, dễ đọc
}

// NewResponse tạo một response mới từ request
func NewResponse(req *Request) *Response {
	return &Response{
		SchemaVersion: req.SchemaVersion,
		RequestID:     req.RequestID,
		HubID:         req.HubID,
		Timestamp:     time.Now().UTC(),
		Action:        string(req.Action),
		CameraID:      req.CamID,
		Result:        ResultOK,
	}
}

// NewErrorResponse tạo một response lỗi từ request
func NewErrorResponse(req *Request, errCode ErrorCode, message string) *Response {
	resp := NewResponse(req)
	resp.Result = ResultError
	resp.ErrorCode = &errCode
	resp.Message = message
	return resp
}

// ActionType định nghĩa các loại thao tác với camera
type ActionType string

const (
	ActionAdd      ActionType = "add"
	ActionUpdate   ActionType = "update"
	ActionDelete   ActionType = "delete"
	ActionLiveview ActionType = "liveview"
)

// Coordinates chứa thông tin tọa độ GPS của camera
type Coordinates struct {
	Latitude  float64 `json:"latitude,omitempty"`  // Vĩ độ
	Longitude float64 `json:"longitude,omitempty"` // Kinh độ
}

// PTZConfig chứa cấu hình PTZ của camera
type PTZConfig struct {
	Supported bool     `json:"supported,omitempty"` // Camera hỗ trợ PTZ
	Presets   []string `json:"presets,omitempty"`   // Danh sách preset
}

// ROIPoint là một điểm trong vùng quan tâm (Region of Interest)
type ROIPoint [2]float64 // Mảng 2 phần tử [x, y] với giá trị từ 0-1

// ROI định nghĩa một vùng quan tâm (Region of Interest)
type ROI struct {
	ID     string     `json:"id"`     // ID vùng
	Type   string     `json:"type"`   // Kiểu vùng: polygon / rectangle
	Points []ROIPoint `json:"points"` // Danh sách điểm định nghĩa vùng
}

// CameraInfo chứa thông tin của camera
type CameraInfo struct {
	RTSP          string      `json:"rtsp,omitempty"`           // URL RTSP của camera
	Channel       int         `json:"channel,omitempty"`        // Kênh của camera
	Name          string      `json:"name,omitempty"`           // Tên hiển thị của camera
	Coordinates   Coordinates `json:"coordinates,omitempty"`    // Tọa độ GPS của camera
	ModelAssigned string      `json:"model_assigned,omitempty"` // Model AI gán cho camera
	PTZ           PTZConfig   `json:"ptz,omitempty"`            // Cấu hình PTZ
	ROI           []ROI       `json:"roi,omitempty"`            // Danh sách vùng phát hiện
}

type LiveView struct {
	Status LiveViewActionType `json:"status"`
}

type LiveViewActionType string

const (
	LiveViewActionStart LiveViewActionType = "start"
	LiveViewActionStop  LiveViewActionType = "stop"
	LiveViewActionPause LiveViewActionType = "pause"
)

// ZoneActionType định nghĩa các loại thao tác với zone
type ZoneActionType string

const (
	ZoneActionAdd    ZoneActionType = "add_zone"
	ZoneActionUpdate ZoneActionType = "update_zone"
	ZoneActionDelete ZoneActionType = "delete_zone"
)

// ZoneType định nghĩa các loại hình học của zone
type ZoneType string

const (
	ZoneTypePolygon   ZoneType = "polygon"
	ZoneTypeRectangle ZoneType = "rectangle"
	ZoneTypeLine      ZoneType = "line" // tripwire
)

// ZonePoint là một điểm trong zone
type ZonePoint [2]float64 // Mảng 2 phần tử [x, y] với giá trị từ 0-1

// ZoneRect định nghĩa hình chữ nhật [x, y, width, height]
type ZoneRect [4]float64

// ZoneAttributes chứa các thuộc tính tùy chọn của zone
type ZoneAttributes map[string]interface{}

// Zone định nghĩa một vùng trong camera
type Zone struct {
	ID         string         `json:"id"`                   // ID duy nhất của zone trong camera
	Type       ZoneType       `json:"type"`                 // Loại hình học: polygon, rectangle, line
	Label      string         `json:"label,omitempty"`      // Nhãn hiển thị trên UI
	Points     []ZonePoint    `json:"points,omitempty"`     // Danh sách điểm cho polygon hoặc line
	Rect       ZoneRect       `json:"rect,omitempty"`       // Tọa độ cho rectangle [x, y, width, height]
	Rule       string         `json:"rule,omitempty"`       // Quy tắc áp dụng cho zone
	Attributes ZoneAttributes `json:"attributes,omitempty"` // Các thuộc tính bổ sung
}
