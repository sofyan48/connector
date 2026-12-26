package logger

/*
	Traffic Log

	This script log the traffic of HTTP requests

*/
import (
	"net/http"
	"strconv"
	"time"
)

// Log HTTP request. The line is written in a go routine to prevent any blocking
// in reverse proxy router.
//
// clientIP must be resolved by the caller (e.g. via the access rule / trusted proxy
// aware resolver) instead of being derived here, so that untrusted proxy headers
// (X-Forwarded-For, X-Real-IP, etc.) cannot be used to spoof the logged source IP.
func (l *Logger) LogHTTPRequest(r *http.Request, reqclass string, statusCode int, downstreamHostname string, upstreamHostname string, clientIP string) {
	//The request must not be used anymore once its handler returned, so read it here
	line := "[" + time.Now().Format("2006-01-02 15:04:05.000000") + "] [router:" + toSingleLine(reqclass) + "] [origin:" + toSingleLine(downstreamHostname) + "] [client: " + toSingleLine(clientIP) + "] [useragent: " + toSingleLine(r.UserAgent()) + "] " + toSingleLine(r.Method) + " " + toSingleLine(r.RequestURI) + " " + strconv.Itoa(statusCode)
	go l.writeLine(line)
}
