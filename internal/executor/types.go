package executor

// RegisterRequest is the request to register an executor
type RegisterRequest struct {
	Name     string
	Type     string
	Host     string
	Port     int
	Labels   map[string]string
	Capacity ExecutorCapacity
}

// ExecutorCapacity represents the capacity of an executor
type ExecutorCapacity struct {
	MaxWorkers  int
	MaxMemoryMB int
	MaxCPUCores float64
}

// RegisterResponse is the response after registering an executor
type RegisterResponse struct {
	ID string
}
