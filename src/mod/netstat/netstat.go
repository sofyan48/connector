package netstat

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/net"
	"github.com/sofyan48/connector/mod/info/logger"
	"github.com/sofyan48/connector/mod/utils"
)

const sampleInterval = time.Second

// FlowStat is the traffic rate in bits per second, measured at Time
type FlowStat struct {
	Time int64 //Unix time in milliseconds
	RX   int64
	TX   int64
}

// RawFlowStat is the total number of bits since the system started
type RawFlowStat struct {
	RX int64
	TX int64
}

// NetStatBuffers samples the network interfaces once per second. It keeps the
// latest samples and sends each new one to the connected streams.
type NetStatBuffers struct {
	logger    *logger.Logger
	stop      chan struct{}
	closeOnce sync.Once

	//Only used by the sampler
	previous     RawFlowStat
	previousTime time.Time //Zero if there is no measurement yet

	mu          sync.Mutex
	stats       []FlowStat //Oldest first, the length never changes
	subscribers map[chan FlowStat]struct{}
	closed      bool
}

// Get a new network statistic buffers
func NewNetStatBuffer(recordCount int, systemWideLogger *logger.Logger) (*NetStatBuffers, error) {
	n := newBuffers(recordCount, time.Now(), systemWideLogger)

	//Get the initial measurement
	rx, tx, err := n.GetNetworkInterfaceStats()
	if err != nil {
		systemWideLogger.PrintAndLog("netstat", "Unable to get NIC stats: ", err)
	} else {
		n.record(RawFlowStat{RX: rx, TX: tx}, time.Now())
	}

	go n.run()
	return n, nil
}

// newBuffers creates the buffers filled with zeros, without starting the sampler
func newBuffers(recordCount int, now time.Time, systemWideLogger *logger.Logger) *NetStatBuffers {
	n := &NetStatBuffers{
		logger:      systemWideLogger,
		stop:        make(chan struct{}),
		stats:       make([]FlowStat, recordCount),
		subscribers: map[chan FlowStat]struct{}{},
	}
	for i := range n.stats {
		n.stats[i].Time = now.Add(-time.Duration(recordCount-1-i) * sampleInterval).UnixMilli()
	}
	return n
}

// run updates the buffer every second until the buffers are closed
func (n *NetStatBuffers) run() {
	ticker := time.NewTicker(sampleInterval)
	defer ticker.Stop()
	failing := false
	for {
		select {
		case <-n.stop:
			n.logger.PrintAndLog("netstat", "Netstats listener stopped", nil)
			return
		case <-ticker.C:
			rx, tx, err := n.GetNetworkInterfaceStats()
			if err != nil {
				//Log only the first error in a row, and keep trying
				if !failing {
					n.logger.PrintAndLog("netstat", "Failed to get network interface stats", err)
				}
				failing = true
				continue
			}
			failing = false
			n.record(RawFlowStat{RX: rx, TX: tx}, time.Now())
		}
	}
}

// record adds the average rate since the previous measurement. The first
// measurement is only the starting point.
func (n *NetStatBuffers) record(current RawFlowStat, now time.Time) {
	previous, elapsed := n.previous, now.Sub(n.previousTime)
	first := n.previousTime.IsZero()
	if !first && elapsed <= 0 {
		return
	}
	n.previous, n.previousTime = current, now
	if first {
		return
	}

	rate := func(from int64, to int64) int64 {
		//The counters go back if an interface is removed or reset
		return int64(float64(max(to-from, 0)) / elapsed.Seconds())
	}
	stat := FlowStat{Time: now.UnixMilli(), RX: rate(previous.RX, current.RX), TX: rate(previous.TX, current.TX)}

	n.mu.Lock()
	defer n.mu.Unlock()
	copy(n.stats, n.stats[1:])
	n.stats[len(n.stats)-1] = stat
	for subscriber := range n.subscribers {
		select {
		case subscriber <- stat:
		default:
			//Too slow. End its stream, the browser reconnects and gets the history again
			delete(n.subscribers, subscriber)
			close(subscriber)
		}
	}
}

// history returns a copy of the samples, oldest first
func (n *NetStatBuffers) history() []FlowStat {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.stats)
}

// subscribe returns the samples so far and a channel with all later ones. The
// channel is closed if the reader is too slow or the buffers are closed.
func (n *NetStatBuffers) subscribe() ([]FlowStat, chan FlowStat) {
	n.mu.Lock()
	defer n.mu.Unlock()
	subscriber := make(chan FlowStat, 10)
	if n.closed {
		close(subscriber)
	} else {
		n.subscribers[subscriber] = struct{}{}
	}
	return slices.Clone(n.stats), subscriber
}

func (n *NetStatBuffers) unsubscribe(subscriber chan FlowStat) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.subscribers, subscriber)
}

func (n *NetStatBuffers) HandleGetBufferedNetworkInterfaceStats(w http.ResponseWriter, r *http.Request) {
	stats := n.history()
	arr, _ := utils.GetBool(r, "array")
	if arr {
		//Restructure it into array
		info := struct {
			Rx []int64
			Tx []int64
		}{[]int64{}, []int64{}}
		for _, stat := range stats {
			info.Rx = append(info.Rx, stat.RX)
			info.Tx = append(info.Tx, stat.TX)
		}
		js, _ := json.Marshal(info)
		utils.SendJSONResponse(w, string(js))
	} else {
		js, _ := json.Marshal(stats)
		utils.SendJSONResponse(w, string(js))
	}
}

// Close stops the sampler and ends all streams
func (n *NetStatBuffers) Close() {
	n.closeOnce.Do(func() {
		close(n.stop)
		n.mu.Lock()
		defer n.mu.Unlock()
		n.closed = true
		for subscriber := range n.subscribers {
			delete(n.subscribers, subscriber)
			close(subscriber)
		}
	})
}

func (n *NetStatBuffers) HandleGetNetworkInterfaceStats(w http.ResponseWriter, r *http.Request) {
	rx, tx, err := n.GetNetworkInterfaceStats()
	if err != nil {
		utils.SendErrorResponse(w, err.Error())
		return
	}

	currnetNetSpec := struct {
		RX int64
		TX int64
	}{
		rx,
		tx,
	}

	js, _ := json.Marshal(currnetNetSpec)
	utils.SendJSONResponse(w, string(js))
}

// Get network interface stats, return accumulated rx bits, tx bits and error if any
func (n *NetStatBuffers) GetNetworkInterfaceStats() (int64, int64, error) {
	// Get aggregated network I/O stats for all interfaces
	counters, err := net.IOCounters(false)
	if err != nil {
		return 0, 0, err
	}
	if len(counters) == 0 {
		return 0, 0, errors.New("no network interfaces found")
	}

	var totalRx, totalTx uint64
	for _, counter := range counters {
		totalRx += counter.BytesRecv
		totalTx += counter.BytesSent
	}

	// Convert bytes to bits with overflow check
	const maxInt64 = int64(^uint64(0) >> 1)
	if totalRx*8 > uint64(maxInt64) || totalTx*8 > uint64(maxInt64) {
		return 0, 0, errors.New("overflow detected when converting uint64 to int64")
	}
	return int64(totalRx * 8), int64(totalTx * 8), nil
}
