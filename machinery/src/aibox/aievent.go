package aibox

// AIEvent đại diện cho một sự kiện được phát hiện bởi mô hình AI
type AIEvent struct {
	SchemaVersion string `json:"schema_version,omitempty"` // Phiên bản schema để Hub/VMS biết format
	EventID       string `json:"event_id,omitempty"`       // ID duy nhất cho mỗi yêu cầu, dùng để idempotent
	HubID         string `json:"hub_id,omitempty"`         // Định danh AI Box (Hub) nhận lệnh
	AgentId       string `json:"cam_id"`
	Status        int    `json:"status,omitempty"`
	Message       string `json:"message,omitempty"`
	Data          any    `json:"data,omitempty"`
}

// DetectedObject chứa thông tin về một đối tượng được phát hiện trong sự kiện
type DetectedObject struct {
	Class       string    `json:"class"`        // Loại đối tượng (ví dụ: "person", "car", "animal")
	Confidence  float64   `json:"confidence"`   // Độ tin cậy của việc phát hiện (0-1)
	BoundingBox Box       `json:"bounding_box"` // Tọa độ khung bao quanh đối tượng
	TrackID     string    `json:"track_id"`     // ID theo dõi đối tượng qua các frame
	Attributes  Attribute `json:"attributes"`   // Các thuộc tính bổ sung của đối tượng
	Direction   string    `json:"direction"`    // Hướng di chuyển của đối tượng
	Speed       float64   `json:"speed"`        // Tốc độ di chuyển (đơn vị tùy chọn)
}

// Box đại diện cho tọa độ khung bao quanh đối tượng
type Box struct {
	X      float64 `json:"x"`      // Tọa độ X của góc trên bên trái
	Y      float64 `json:"y"`      // Tọa độ Y của góc trên bên trái
	Width  float64 `json:"width"`  // Chiều rộng của khung
	Height float64 `json:"height"` // Chiều cao của khung
}

// Attribute chứa các thuộc tính bổ sung của đối tượng được phát hiện
type Attribute struct {
	Color       string `json:"color"`        // Màu sắc chủ đạo
	Size        string `json:"size"`         // Kích thước (nhỏ, trung bình, lớn)
	Age         string `json:"age"`          // Ước tính độ tuổi (cho người)
	Gender      string `json:"gender"`       // Giới tính (cho người)
	Clothing    string `json:"clothing"`     // Mô tả quần áo (cho người)
	VehicleType string `json:"vehicle_type"` // Loại phương tiện (cho xe)
	Behavior    string `json:"behavior"`     // Hành vi được phát hiện
}
