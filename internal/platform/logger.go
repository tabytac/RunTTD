package platform

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// Logger manages the launcher diagnostics logging session, supporting both in-memory buffering and file writing
type Logger struct {
	mu         sync.Mutex
	seq        uint64 // bumped on every change; the line count stops moving once the buffer is full
	lines      []string
	logToFile  bool
	logPath    string
	fileWarned bool
}

// NewLogger instantiates a new Logger instance
func NewLogger(logToFile bool, logPath string) *Logger {
	return &Logger{logToFile: logToFile, logPath: logPath}
}

func appendToLogFile(path, msg string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(fmt.Sprintf("[%s] %s\n", time.Now().Format(time.RFC3339), msg))
	return err
}

// Append logs a new message to the memory buffer and optionally persists it to the file path
func (l *Logger) Append(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	l.lines = append(l.lines, s)
	if len(l.lines) > 2000 {
		l.lines = l.lines[len(l.lines)-2000:]
	}
	if l.logToFile {
		// One in-memory note, not one per line: the file log is the documented
		// diagnostic channel, so it must not fail without a trace anywhere.
		if err := appendToLogFile(l.logPath, s); err != nil && !l.fileWarned {
			l.fileWarned = true
			l.lines = append(l.lines, fmt.Sprintf("Log to file is on, but %s could not be written: %v", l.logPath, err))
		}
	}
}

// GetAll returns a copy of all log messages collected in the current session
func (l *Logger) GetAll() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, len(l.lines))
	copy(out, l.lines)
	return out
}

// Seq returns a counter that changes whenever the buffer does, so a viewer can
// skip unchanged polls without copying the buffer.
func (l *Logger) Seq() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seq
}

// Clear discards the in-memory session log. Any on-disk log file is left intact.
func (l *Logger) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	l.lines = nil
}

// AppendToLogFileRaw exposes the raw log file writing capability for bootstrapping and panic recovery logging
func AppendToLogFileRaw(path, msg string) {
	appendToLogFile(path, msg)
}
