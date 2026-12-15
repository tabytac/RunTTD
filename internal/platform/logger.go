package platform

import (
	"fmt"
	"os"
	"sync"
	"time"

	"runttd/internal/messages"
)

// Logger keeps the session log in memory, capped at 2000 lines, and can also
// append each line to a file. It is safe for concurrent use.
type Logger struct {
	mu         sync.Mutex
	seq        uint64 // bumped on every change, since the line count stops at the cap
	lines      []string
	logToFile  bool
	logPath    string
	fileWarned bool
}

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

// Append adds s to the in-memory log and, when file logging is on, to the log file.
func (l *Logger) Append(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	l.lines = append(l.lines, s)
	if len(l.lines) > 2000 {
		l.lines = l.lines[len(l.lines)-2000:]
	}
	if l.logToFile {
		// Warn once in memory, not per line; the file log is the main diagnostic
		// channel, so its failure must leave a trace.
		if err := appendToLogFile(l.logPath, s); err != nil && !l.fileWarned {
			l.fileWarned = true
			l.lines = append(l.lines, messages.Text("logs.file_write_warning", messages.Values{"Path": l.logPath, "Cause": err}))
		}
	}
}

// GetAll returns a copy of the in-memory session log.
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

// AppendToLogFileRaw writes msg to the log file and ignores errors, for use before
// a Logger exists or during panic recovery.
func AppendToLogFileRaw(path, msg string) {
	appendToLogFile(path, msg)
}
