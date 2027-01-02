package loadbalance

import (
	"errors"
)

/*
	Algorithm

	How the origin of a request is picked. All of them respect the weights, and only use
	origins with weight 0 if there are no others.
*/

const (
	AlgorithmRandom           = "random" //By weight, the default. Also used for an empty or unknown value
	AlgorithmRoundRobin       = "round-robin"
	AlgorithmLeastConnections = "least-connections"
)

// ParseAlgorithm checks a value sent by a client
func ParseAlgorithm(name string) (string, error) {
	switch name {
	case "":
		return AlgorithmRandom, nil
	case AlgorithmRandom, AlgorithmRoundRobin, AlgorithmLeastConnections:
		return name, nil
	}
	return "", errors.New("unknown load balancing algorithm: " + name)
}

// pickUpstream returns the upstream for the next request and its index
func (m *RouteManager) pickUpstream(upstreams []*Upstream, algorithm string) (*Upstream, int, error) {
	if len(upstreams) < 2 {
		return getRandomUpstreamByWeight(upstreams)
	}
	switch algorithm {
	case AlgorithmRoundRobin:
		return m.pickRoundRobin(upstreams, false)
	case AlgorithmLeastConnections:
		return m.pickRoundRobin(upstreams, true)
	}
	return getRandomUpstreamByWeight(upstreams)
}

// pickRoundRobin is the smooth weighted round robin of nginx. Weights of 3 and 1 give A A B A
// and not A A A B. With leastBusy, only the upstreams with the fewest requests in progress for
// their weight take part, so idle upstreams still take turns
func (m *RouteManager) pickRoundRobin(upstreams []*Upstream, leastBusy bool) (*Upstream, int, error) {
	m.turnMutex.Lock()
	defer m.turnMutex.Unlock()

	onlyFallbacks := true
	for _, upstream := range upstreams {
		if upstream.Weight > 0 {
			onlyFallbacks = false
		}
	}

	candidates := []int{}
	weights := make([]int, len(upstreams))
	lowest := 0.0
	for i, upstream := range upstreams {
		weights[i] = upstream.Weight
		if onlyFallbacks {
			weights[i] = 1
		}
		if weights[i] <= 0 {
			continue
		}
		if leastBusy {
			load := float64(upstream.active.Load()) / float64(weights[i])
			if len(candidates) > 0 && load > lowest {
				continue
			}
			if load < lowest {
				candidates = candidates[:0]
			}
			lowest = load
		}
		candidates = append(candidates, i)
	}
	if len(candidates) == 0 {
		return nil, -1, errors.New("no valid upstream servers available")
	}

	total, picked := 0, candidates[0]
	for _, i := range candidates {
		total += weights[i]
		upstreams[i].turn += weights[i]
		if upstreams[i].turn > upstreams[picked].turn {
			picked = i
		}
	}
	upstreams[picked].turn -= total
	return upstreams[picked], picked, nil
}

// Use runs forward, which sends a request to this upstream, and counts it as in progress until
// it returns. This includes WebSocket connections
func (u *Upstream) Use(forward func()) {
	u.active.Add(1)
	defer u.active.Add(-1)
	forward()
}
