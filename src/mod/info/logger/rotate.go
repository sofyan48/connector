package logger

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sofyan48/connector/mod/utils"
)

type RotateOption struct {
	Enabled    bool   //Whether log rotation is enabled, default false
	MaxSize    int64  //Maximum size of the log file in bytes before rotation (e.g. 10 * 1024 * 1024 for 10MB)
	MaxBackups int    //Maximum number of backup files to keep
	Compress   bool   //Whether to compress the rotated files
	BackupDir  string //Directory to store backup files, if empty, use the same directory as the log file
}

// Stop the log rotation ticker
func (l *Logger) StopLogRotateTicker() {
	if l.logRotateTicker != nil {
		l.logRotateTicker.Stop()
	}
}

// Handle web request trigger log ratation
func (l *Logger) HandleDebugTriggerLogRotation(w http.ResponseWriter, r *http.Request) {
	err := l.RotateLog()
	if err != nil {
		utils.SendErrorResponse(w, "Log rotation error: "+err.Error())
		return
	}
	l.PrintAndLog("logger", "Log rotation triggered via REST API", nil)
	utils.SendOK(w)
}

// rotateOption returns a copy of the current options, disabled if there are none
func (l *Logger) rotateOption() RotateOption {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.RotateOption == nil {
		return RotateOption{}
	}
	return *l.RotateOption
}

// archiveFinishedLog archives the log file of a past month, which is not written anymore
func (l *Logger) archiveFinishedLog(filename string) {
	l.rotateMutex.Lock()
	defer l.rotateMutex.Unlock()
	option := l.rotateOption()
	if !option.Enabled {
		return
	}
	archivedPath, err := moveToBackup(filename, option)
	if err == nil {
		err = l.finishBackup(archivedPath, option)
	}
	if err != nil {
		log.Println("Unable to archive old log file: ", err.Error())
	}
}

// RotateLog moves the current log file to the backups if it has reached the maximum
// size. The log is only paused while the file is replaced, not while it is compressed
func (l *Logger) RotateLog() error {
	l.rotateMutex.Lock()
	defer l.rotateMutex.Unlock()
	option := l.rotateOption()
	if !option.Enabled {
		return nil
	}

	rotatedPath, err := l.replaceLogFile(option)
	l.PrintAndLog("logger", fmt.Sprintf("Log rotation check: need rotate = %v", rotatedPath != "" || err != nil), nil)
	if err != nil || rotatedPath == "" {
		return err
	}
	return l.finishBackup(rotatedPath, option)
}

// replaceLogFile moves the current log file away and starts a new one. Lines logged
// in the meantime wait for it. Return an empty path if no rotation is needed
func (l *Logger) replaceLogFile(option RotateOption) (string, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if l.file == nil {
		return "", nil
	}
	info, err := l.file.Stat()
	if err != nil || info.Size() < option.MaxSize {
		return "", err
	}

	//Some platforms cannot rename a file that is open
	l.file.Close()
	rotatedPath, renameErr := moveToBackup(l.CurrentLogFile, option)

	//Continue logging even if the file could not be moved
	l.lastOpenAttempt = time.Now()
	l.file, err = openLogFile(l.CurrentLogFile)
	if err != nil {
		l.file = nil //Opened again by updateLogFile
	}
	return rotatedPath, errors.Join(renameErr, err)
}

// moveToBackup renames a log file to an unused name in the backup folder
func moveToBackup(filename string, option RotateOption) (string, error) {
	backupDir := option.BackupDir
	if backupDir == "" {
		backupDir = filepath.Dir(filename)
	}
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return "", err
	}

	baseName := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	timestamp := time.Now().Format("20060102-150405")
	backupPath := filepath.Join(backupDir, fmt.Sprintf("%s.%s.log", baseName, timestamp))
	for i := 1; utils.FileExists(backupPath) || utils.FileExists(backupPath+".gz"); i++ {
		//Rotated twice within a second
		backupPath = filepath.Join(backupDir, fmt.Sprintf("%s.%s-%d.log", baseName, timestamp, i))
	}
	if err := os.Rename(filename, backupPath); err != nil {
		return "", err
	}
	return backupPath, nil
}

// finishBackup compresses a new backup if enabled and removes the oldest ones
func (l *Logger) finishBackup(backupPath string, option RotateOption) error {
	if option.Compress {
		if err := compressFile(backupPath); err != nil {
			//Keep the complete file instead of a broken archive
			os.Remove(backupPath + ".gz")
			return err
		}
		os.Remove(backupPath)
	}
	l.mutex.Lock()
	currentLogFile := l.CurrentLogFile
	l.mutex.Unlock()
	return l.cleanupOldBackups(filepath.Dir(backupPath), currentLogFile, option.MaxBackups)
}

func (l *Logger) cleanupOldBackups(backupDir string, excludeFile string, maxBackups int) error {
	if maxBackups <= 0 {
		return nil
	}

	files, err := filepath.Glob(filepath.Join(backupDir, l.Prefix+"_*.log*"))
	if err != nil {
		return err
	}

	filtered := make([]string, 0, len(files))
	for _, file := range files {
		if file == excludeFile {
			continue
		}
		filtered = append(filtered, file)
	}

	if len(filtered) <= maxBackups {
		return nil
	}

	type backupFile struct {
		path    string
		modTime time.Time
	}

	backups := make([]backupFile, 0, len(filtered))
	for _, file := range filtered {
		info, statErr := os.Stat(file)
		if statErr != nil {
			continue
		}
		backups = append(backups, backupFile{path: file, modTime: info.ModTime()})
	}

	if len(backups) <= maxBackups {
		return nil
	}

	sort.Slice(backups, func(i, j int) bool {
		if backups[i].modTime.Equal(backups[j].modTime) {
			return backups[i].path < backups[j].path
		}
		return backups[i].modTime.Before(backups[j].modTime)
	})

	for _, old := range backups[:len(backups)-maxBackups] {
		if err := os.Remove(old.path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	return nil
}

// compressFile compresses the given file using gzip format and creates a .gz file.
func compressFile(filename string) error {
	gzipFilename := filename + ".gz"
	outFile, err := os.Create(gzipFilename)
	if err != nil {
		return err
	}
	defer outFile.Close()

	fileToCompress, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer fileToCompress.Close()

	gzipWriter := gzip.NewWriter(outFile)
	if _, err := io.Copy(gzipWriter, fileToCompress); err != nil {
		return err
	}
	//The original is deleted afterwards, so make sure everything was written
	if err := gzipWriter.Close(); err != nil {
		return err
	}
	return outFile.Close()
}
