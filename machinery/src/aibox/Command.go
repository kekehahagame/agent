package aibox

// Command struct định nghĩa cấu trúc lệnh với các trường cơ bản
type Command struct {
	Command string // lệnh cần thực thi
	ID      string // định danh của lệnh
	Param   string // tham số của lệnh
	Class 	string
}
