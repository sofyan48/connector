package netstat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/sofyan48/connector/mod/utils"
)

const (
	//The login is only checked when a stream starts, so end it now and then.
	//The browser reconnects by itself.
	maxStreamDuration = 10 * time.Minute

	//A client that stopped reading must not block the handler
	streamWriteTimeout = 10 * time.Second
)

// HandleNetworkInterfaceStatsStream sends the traffic rates as server-sent
// events: once "history" with all buffered samples as an array, followed by a
// "sample" for each new one.
func (n *NetStatBuffers) HandleNetworkInterfaceStatsStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		utils.SendErrorResponse(w, "method not allowed")
		return
	}

	history, samples := n.subscribe()
	defer n.unsubscribe(samples)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") //Keeps nginx from delaying the events
	fmt.Fprint(w, "retry: 1000\n")

	controller := http.NewResponseController(w)
	defer controller.SetWriteDeadline(time.Time{}) //The connection may be reused
	send := func(event string, data any) bool {
		js, err := json.Marshal(data)
		if err != nil {
			return false
		}
		//Not supported by every writer, the stream works without
		controller.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, js); err != nil {
			return false
		}
		return controller.Flush() == nil
	}

	if !send("history", history) {
		return
	}
	end := time.NewTimer(maxStreamDuration)
	defer end.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-end.C:
			return
		case sample, open := <-samples:
			if !open || !send("sample", sample) {
				return
			}
		}
	}
}
