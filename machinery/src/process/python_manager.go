package process

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kerberos-io/agent/machinery/src/log"
	"github.com/kerberos-io/agent/machinery/src/models"
)

// PythonProcess manages the lifecycle of a Python client process
type PythonProcess struct {
	config  *models.PythonClient
	cmd     *exec.Cmd
	ctx     context.Context
	cancel  context.CancelFunc
	mu      sync.Mutex
	running bool
}

// NewPythonProcess creates a new PythonProcess instance
func NewPythonProcess(config *models.PythonClient) *PythonProcess {
	return &PythonProcess{
		config:  config,
		running: false,
	}
}

// isProcessRunning checks if a process with the given PID is still running
func isProcessRunning(pid int) bool {
	if pid <= 0 {
		return false
	}

	// Check if process exists by sending signal 0
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}

	err = process.Signal(syscall.Signal(0))
	return err == nil
}

// findPythonProcesses finds all Python processes running the target script
func (p *PythonProcess) findPythonProcesses() ([]int, error) {
	if p.config.Script == "" {
		return nil, fmt.Errorf("script path is empty")
	}

	// Get the absolute path of the script for matching
	absScript, err := filepath.Abs(p.config.Script)
	if err != nil {
		absScript = p.config.Script
	}
	scriptName := filepath.Base(absScript)

	cmdLine := fmt.Sprintf("%s %s %s=%s", p.config.Command, p.config.Script, p.config.ConfigArg, p.config.ConfigPath)
	log.Log.Info("pgrep -f " + cmdLine)

	// Use pgrep to find processes
	// pgrep -f searches full command line including arguments
	cmd := exec.Command("pgrep", "-f", cmdLine)
	output, err := cmd.Output()
	if err != nil {
		// pgrep returns exit code 1 when no processes found - this is not an error
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return []int{}, nil
		}
		// For other errors, try alternative method
		log.Log.Warning(fmt.Sprintf("process.PythonProcess.findPythonProcesses(): pgrep failed: %v, trying alternative method", err))
		return p.findPythonProcessesAlt()
	}

	// Parse PIDs from output
	var pids []int
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			log.Log.Warning(fmt.Sprintf("process.PythonProcess.findPythonProcesses(): Invalid PID: %s", line))
			continue
		}

		// Verify this is actually our script by checking cmdline
		if p.verifyProcessScript(pid, scriptName) {
			pids = append(pids, pid)
		}
	}

	return pids, nil
}

// findPythonProcessesAlt is an alternative method using ps command
func (p *PythonProcess) findPythonProcessesAlt() ([]int, error) {
	scriptName := filepath.Base(p.config.Script)

	// Use ps to find Python processes
	cmd := exec.Command("ps", "aux")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to run ps command: %v", err)
	}

	var pids []int
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		// Skip if line doesn't contain our script name
		if !strings.Contains(line, scriptName) {
			continue
		}

		// Skip if it's not a Python process
		if !strings.Contains(line, "python") {
			continue
		}

		// Parse PID from ps output (second column)
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		pid, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}

		pids = append(pids, pid)
	}

	return pids, nil
}

// verifyProcessScript checks if a process is running our target script
func (p *PythonProcess) verifyProcessScript(pid int, scriptName string) bool {
	// Read the cmdline from /proc
	cmdlineFile := fmt.Sprintf("/proc/%d/cmdline", pid)
	data, err := os.ReadFile(cmdlineFile)
	if err != nil {
		return false
	}

	// cmdline is null-separated, convert to space-separated
	cmdline := strings.ReplaceAll(string(data), "\x00", " ")

	// Check if it contains our script name
	return strings.Contains(cmdline, scriptName)
}

// killExistingProcesses kills all existing Python processes running our script
func (p *PythonProcess) killExistingProcesses() error {
	pids, err := p.findPythonProcesses()
	if err != nil {
		log.Log.Warning(fmt.Sprintf("process.PythonProcess.killExistingProcesses(): Failed to find processes: %v", err))
		return err
	}

	if len(pids) == 0 {
		log.Log.Info("process.PythonProcess.killExistingProcesses(): No existing processes found")
		return nil
	}

	log.Log.Info(fmt.Sprintf("process.PythonProcess.killExistingProcesses(): Found %d existing process(es) to kill: %v", len(pids), pids))

	for _, pid := range pids {
		// Skip our own process if somehow detected
		if p.cmd != nil && p.cmd.Process != nil && pid == p.cmd.Process.Pid {
			continue
		}

		log.Log.Info(fmt.Sprintf("process.PythonProcess.killExistingProcesses(): Killing process %d", pid))

		// Try to get process group and kill it
		pgid, err := syscall.Getpgid(pid)
		if err == nil {
			// Kill the entire process group
			syscall.Kill(-pgid, syscall.SIGTERM)
		} else {
			// Just kill the process
			process, err := os.FindProcess(pid)
			if err == nil {
				process.Signal(syscall.SIGTERM)
			}
		}

		// Wait a bit for graceful shutdown
		time.Sleep(500 * time.Millisecond)

		// Check if still running and force kill if needed
		if isProcessRunning(pid) {
			log.Log.Warning(fmt.Sprintf("process.PythonProcess.killExistingProcesses(): Process %d still running, force killing", pid))
			if pgid, err := syscall.Getpgid(pid); err == nil {
				syscall.Kill(-pgid, syscall.SIGKILL)
			} else {
				process, err := os.FindProcess(pid)
				if err == nil {
					process.Kill()
				}
			}
		}
	}

	// Wait a bit to ensure processes are cleaned up
	time.Sleep(500 * time.Millisecond)

	return nil
}

// Start starts the Python process with the configured parameters
func (p *PythonProcess) Start(parentCtx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Check if already running
	if p.running {
		return fmt.Errorf("python process is already running")
	}

	// Check if enabled
	if !p.config.Enabled {
		log.Log.Info("process.PythonProcess.Start(): Python client is disabled in configuration")
		return nil
	}

	// Validate configuration
	if p.config.Command == "" || p.config.Script == "" {
		return fmt.Errorf("python command or script path is empty")
	}

	// Check for and kill any existing Python processes running our script
	// This handles cases where:
	// - Process was started manually
	// - Process wasn't properly killed before
	// - App crashed and restarted
	log.Log.Info("process.PythonProcess.Start(): Checking for existing Python processes...")
	if err := p.killExistingProcesses(); err != nil {
		log.Log.Warning(fmt.Sprintf("process.PythonProcess.Start(): Error killing existing processes: %v", err))
		// Continue anyway - this is not a fatal error
	}

	// Create a cancellable context
	p.ctx, p.cancel = context.WithCancel(parentCtx)

	// Build command arguments
	args := []string{p.config.Script}
	if p.config.ConfigArg != "" && p.config.ConfigPath != "" {
		args = append(args, p.config.ConfigArg+"="+p.config.ConfigPath)
	}

	// Create the command
	p.cmd = exec.CommandContext(p.ctx, p.config.Command, args...)

	// Set working directory if specified
	if p.config.WorkingDir != "" {
		absWorkingDir, err := filepath.Abs(p.config.WorkingDir)
		if err != nil {
			return fmt.Errorf("failed to resolve working directory: %v", err)
		}
		p.cmd.Dir = absWorkingDir
		log.Log.Info(fmt.Sprintf("process.PythonProcess.Start(): Working directory set to: %s", absWorkingDir))
	}

	// Forward stdout and stderr to logs
	p.cmd.Stdout = &logWriter{prefix: "[Python Client] "}
	p.cmd.Stderr = &logWriter{prefix: "[Python Client ERR] "}

	// Set process group ID to allow killing the entire process tree
	p.cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	// Start the process
	log.Log.Info(fmt.Sprintf("process.PythonProcess.Start(): Starting Python client: %s %v", p.config.Command, args))
	if err := p.cmd.Start(); err != nil {
		p.cancel()
		return fmt.Errorf("failed to start python process: %v", err)
	}

	p.running = true
	log.Log.Info(fmt.Sprintf("process.PythonProcess.Start(): Python client started with PID: %d", p.cmd.Process.Pid))

	// Monitor the process in a goroutine
	go p.monitor()

	return nil
}

// Stop stops the Python process gracefully
func (p *PythonProcess) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		log.Log.Info("process.PythonProcess.Stop(): Python process is not running")
		return nil
	}

	log.Log.Info("process.PythonProcess.Stop(): Stopping Python client...")

	// Cancel the context first
	if p.cancel != nil {
		p.cancel()
	}

	// Try graceful shutdown first (SIGTERM)
	if p.cmd != nil && p.cmd.Process != nil {
		// Send SIGTERM to the process group
		pgid, err := syscall.Getpgid(p.cmd.Process.Pid)
		if err == nil {
			log.Log.Info(fmt.Sprintf("process.PythonProcess.Stop(): Sending SIGTERM to process group %d", pgid))
			syscall.Kill(-pgid, syscall.SIGTERM)
		} else {
			log.Log.Warning(fmt.Sprintf("process.PythonProcess.Stop(): Failed to get pgid: %v, sending SIGTERM to process only", err))
			p.cmd.Process.Signal(syscall.SIGTERM)
		}

		// Wait for process to exit with timeout
		done := make(chan error, 1)
		go func() {
			done <- p.cmd.Wait()
		}()

		select {
		case err := <-done:
			if err != nil {
				log.Log.Info(fmt.Sprintf("process.PythonProcess.Stop(): Python client exited with error: %v", err))
			} else {
				log.Log.Info("process.PythonProcess.Stop(): Python client stopped gracefully")
			}
		case <-time.After(5 * time.Second):
			// Force kill if graceful shutdown failed
			log.Log.Warning("process.PythonProcess.Stop(): Graceful shutdown timeout, force killing...")
			if pgid, err := syscall.Getpgid(p.cmd.Process.Pid); err == nil {
				syscall.Kill(-pgid, syscall.SIGKILL)
			} else {
				p.cmd.Process.Kill()
			}
			log.Log.Info("process.PythonProcess.Stop(): Python client force killed")
		}
	}

	p.running = false
	return nil
}

// IsRunning returns true if the Python process is currently running
func (p *PythonProcess) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// monitor watches the process and updates the running state
func (p *PythonProcess) monitor() {
	if p.cmd == nil {
		return
	}

	err := p.cmd.Wait()

	p.mu.Lock()
	p.running = false
	p.mu.Unlock()

	if err != nil {
		if p.ctx.Err() != nil {
			// Process was cancelled intentionally
			log.Log.Info("process.PythonProcess.monitor(): Python client stopped by context cancellation")
		} else {
			// Process exited unexpectedly
			log.Log.Error(fmt.Sprintf("process.PythonProcess.monitor(): Python client exited unexpectedly: %v", err))
		}
	} else {
		log.Log.Info("process.PythonProcess.monitor(): Python client exited normally")
	}
}

// logWriter is a custom writer that forwards output to the logger
type logWriter struct {
	prefix string
}

func (lw *logWriter) Write(p []byte) (n int, err error) {
	message := lw.prefix + string(p)
	// Remove trailing newline if present
	if len(message) > 0 && message[len(message)-1] == '\n' {
		message = message[:len(message)-1]
	}
	log.Log.Info(message)
	return len(p), nil
}

// GetPID returns the process ID of the running Python process
func (p *PythonProcess) GetPID() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.cmd != nil && p.cmd.Process != nil {
		return p.cmd.Process.Pid
	}
	return -1
}

// Restart stops and restarts the Python process
func (p *PythonProcess) Restart(parentCtx context.Context) error {
	log.Log.Info("process.PythonProcess.Restart(): Restarting Python client...")

	// Stop the current process
	if err := p.Stop(); err != nil {
		log.Log.Warning(fmt.Sprintf("process.PythonProcess.Restart(): Error stopping process: %v", err))
	}

	// Wait a moment before restarting
	time.Sleep(1 * time.Second)

	// Start a new process
	return p.Start(parentCtx)
}
