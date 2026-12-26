package logger

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

/*
	Connector Logger

	This script is designed to make a managed log for the Connector
	and replace the ton of log.Println in the system core.
	The core logger is based in golang's build-in log package
*/

type Logger struct {
	Prefix         string        //Prefix for log files
	LogFolder      string        //Folder to store the log  file
	CurrentLogFile string        //Current writing filename
	RotateOption   *RotateOption //Options for log rotation, see rotate.go

	//Internal
	logRotateTicker *time.Ticker
	mutex           sync.Mutex //Guards the fields below, CurrentLogFile and RotateOption
	file            *os.File   //nil if not logging to file
	closed          bool
	lastOpenAttempt time.Time  //Limits the retries after the log file could not be opened
	rotateMutex     sync.Mutex //Held during a whole rotation, take it before mutex
}

// Create a new logger that log to files
func NewLogger(logFilePrefix string, logFolder string) (*Logger, error) {
	err := os.MkdirAll(logFolder, 0775)
	if err != nil {
		return nil, err
	}

	thisLogger := Logger{
		Prefix:    logFilePrefix,
		LogFolder: logFolder,
	}

	//Create the log file if not exists
	logFilePath := thisLogger.getLogFilepath()
	f, err := openLogFile(logFilePath)
	if err != nil {
		return nil, err
	}
	thisLogger.CurrentLogFile = logFilePath
	thisLogger.file = f

	//Initiate the log rotation ticker
	thisLogger.logRotateTicker = time.NewTicker(1 * time.Hour)
	go func() {
		for range thisLogger.logRotateTicker.C {
			err := thisLogger.RotateLog()
			if err != nil {
				log.Println("Log rotation error: ", err.Error())
			}
		}
	}()

	return &thisLogger, nil
}

// Create a fmt logger that only log to STDOUT
func NewFmtLogger() (*Logger, error) {
	return &Logger{
		Prefix:         "",
		LogFolder:      "",
		CurrentLogFile: "",
		file:           nil,
	}, nil
}

// SetRotateOption will set the log rotation option
func (l *Logger) SetRotateOption(option *RotateOption) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.RotateOption = option
}

func (l *Logger) getLogFilepath() string {
	year, month, _ := time.Now().Date()
	return filepath.Join(l.LogFolder, l.Prefix+"_"+strconv.Itoa(year)+"-"+strconv.Itoa(int(month))+".log")
}

// PrintAndLog will log the message to file and print the log to STDOUT
func (l *Logger) PrintAndLog(title string, message string, originalError error) {
	go func() {
		l.Log(title, message, originalError, true)
	}()
}

// Println is a fast snap-in replacement for log.Println
func (l *Logger) Println(v ...interface{}) {
	//Convert the array of interfaces into string
	message := fmt.Sprint(v...)
	go func() {
		l.Log("internal", string(message), nil, true)
	}()
}

func (l *Logger) Log(title string, errorMessage string, originalError error, copyToSTDOUT bool) {
	logLine := "[" + time.Now().Format("2006-01-02 15:04:05.000000") + "] [" + toSingleLine(title) + "] "
	if originalError == nil {
		logLine += "[system:info] " + toSingleLine(errorMessage)
	} else {
		logLine += "[system:error] " + toSingleLine(errorMessage) + ": " + toSingleLine(originalError.Error())
	}

	if written := l.writeLine(logLine); !written || copyToSTDOUT {
		//Use STDOUT instead of logger
		fmt.Println(logLine)
	}
}

// openRetryInterval is the time between attempts to open a log file after a failure
const openRetryInterval = 10 * time.Second

func openLogFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0755)
}

// writeLine appends a line to the log file. Return false if it was not written
func (l *Logger) writeLine(line string) bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.updateLogFile()
	if l.file == nil {
		return false
	}
	_, err := l.file.WriteString(line + "\n")
	return err == nil
}

var lineBreakReplacer = strings.NewReplacer("\r", "\\r", "\n", "\\n")

func toSingleLine(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	return lineBreakReplacer.Replace(s)
}

// updateLogFile changes to a new log file if the month has changed, and opens the
// file again if that failed before. The mutex must be held
func (l *Logger) updateLogFile() {
	if l.closed || l.LogFolder == "" {
		return
	}

	expectedLogFile := l.getLogFilepath()
	if l.file != nil && l.CurrentLogFile != expectedLogFile {
		//Change of month. Archiving can take long, so do not hold up the log for it
		l.file.Close()
		l.file = nil
		l.lastOpenAttempt = time.Time{}
		go l.archiveFinishedLog(l.CurrentLogFile)
	}

	if l.file == nil && time.Since(l.lastOpenAttempt) >= openRetryInterval {
		l.lastOpenAttempt = time.Now()
		f, err := openLogFile(expectedLogFile)
		if err != nil {
			log.Println("Unable to open log file, retrying later: ", err.Error())
			return
		}
		l.file = f
		l.CurrentLogFile = expectedLogFile
	}
}

func (l *Logger) Close() {
	l.mutex.Lock()
	l.closed = true
	if l.file != nil {
		if err := l.file.Close(); err != nil {
			log.Println("Error closing log file:", err)
		}
		l.file = nil
	}
	l.mutex.Unlock()
	l.StopLogRotateTicker()
}
