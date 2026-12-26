package logger

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// readAllLogs returns the content of all log files in a folder, compressed or not
func readAllLogs(t *testing.T, folder string) string {
	t.Helper()
	paths, _ := filepath.Glob(filepath.Join(folder, "*.log*"))
	all := strings.Builder{}
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			continue //Compressed in the meantime
		}
		var reader io.Reader = f
		if strings.HasSuffix(path, ".gz") {
			if reader, err = gzip.NewReader(f); err != nil {
				f.Close()
				continue //Not complete yet
			}
		}
		io.Copy(&all, reader)
		f.Close()
	}
	return all.String()
}

func waitForLines(t *testing.T, folder string, marker string, want int) {
	t.Helper()
	got := 0
	for range 300 {
		if got = strings.Count(readAllLogs(t, folder), marker); got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("found %d of %d logged lines", got, want)
}

// Requests logged during a rotation used to be lost, as the file was closed
// until the backup was compressed
func TestNoLinesLostDuringRotation(t *testing.T) {
	for _, compress := range []bool{false, true} {
		t.Run(fmt.Sprintf("compress=%v", compress), func(t *testing.T) {
			folder := t.TempDir()
			l, err := NewLogger("zr", folder)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			l.SetRotateOption(&RotateOption{Enabled: true, MaxSize: 1, Compress: compress})

			//Also covers several rotations within a second, which must not overwrite each other
			const rounds, perRound = 8, 200
			r := httptest.NewRequest("GET", "http://a.example.com/request-marker", nil)
			for range rounds {
				for range perRound {
					l.LogHTTPRequest(r, "host-http", 200, "a.example.com", "b", "203.0.113.5")
				}
				if err := l.RotateLog(); err != nil {
					t.Fatal(err)
				}
			}
			waitForLines(t, folder, "request-marker", rounds*perRound)
		})
	}
}

func TestMonthChangeArchivesOldLog(t *testing.T) {
	folder := t.TempDir()
	l, err := NewLogger("zr", folder)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.SetRotateOption(&RotateOption{Enabled: true, MaxSize: 1 << 20, Compress: true})
	l.Log("internal", "line-marker old", nil, false)

	//Pretend that the current file is the one of an earlier month
	l.mutex.Lock()
	oldFile := filepath.Join(folder, "zr_2001-1.log")
	if err := os.Rename(l.CurrentLogFile, oldFile); err != nil {
		t.Fatal(err)
	}
	l.CurrentLogFile = oldFile
	l.mutex.Unlock()

	for i := range 20 {
		go l.Log("internal", fmt.Sprint("line-marker ", i), nil, false)
	}
	waitForLines(t, folder, "line-marker", 21)
	for range 300 {
		if backups, _ := filepath.Glob(filepath.Join(folder, "zr_2001-1.*.log.gz")); len(backups) == 1 {
			if _, err := os.Stat(oldFile); os.IsNotExist(err) {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the old log file was not archived")
}

// Logging used to stay off until a restart if the file could not be opened once,
// e.g. because the process was out of file descriptors
func TestLogFileIsReopenedAfterFailure(t *testing.T) {
	l, err := NewLogger("zr", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.mutex.Lock()
	l.file.Close()
	l.file = nil
	l.lastOpenAttempt = time.Now()
	l.mutex.Unlock()

	if l.writeLine("too early") {
		t.Fatal("the retry must be delayed")
	}
	l.mutex.Lock()
	l.lastOpenAttempt = time.Now().Add(-openRetryInterval)
	l.mutex.Unlock()
	if !l.writeLine("back again") {
		t.Fatal("the log file was not opened again")
	}

	l.Close()
	if l.writeLine("after close") {
		t.Fatal("a closed logger must not open its file again")
	}
}
