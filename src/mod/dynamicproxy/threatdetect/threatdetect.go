package threatdetect

/*
	threatdetect.go

	Looks for attacks in the requests that passed all other checks, and for sensitive
	data in the responses of the upstreams.

	The request itself is never blocked, but its client can be banned if the attack is
	clear. The start of both bodies is copied while they
	pass through and inspected in the background, so streams keep working and the
	traffic does not wait for the inspection. If there is more traffic than the
	workers can inspect, the excess is not inspected.

	Not inspected: WebSocket messages, CONNECT and other upgraded connections,
	responses compressed with Brotli or zstd, and what follows the start of a body.
*/

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
)

const (
	ModeOff     = ""        //Default
	ModePreview = "preview" //Only record what is detected

	//Inspections waiting for a worker. Bounds the memory used for the copied bodies and headers
	queueLength         = 512 //Requests, with up to 8 KB of the body
	responseQueueLength = 256 //Responses, with up to 64 KB
	responseTurn        = 4   //Every 4th inspection of a worker is a response if any waits

	dropReportPause  = time.Minute
	maxExclusions    = 100
	maxPathLength    = 256
	maxListedRuleIDs = 8
	clearAttackRules = 2 //Different rules of one category that have to match a request for a ban
)

// owaspRuleID matches the IDs of the OWASP rules in use, see exploits.Signature
var owaspRuleID = regexp.MustCompile(`^9[345][0-9]{4}$`)

// Config is the threat detection of a host
type Config struct {
	Mode          string   //ModeOff or ModePreview
	ExcludedPaths []string //Requests to paths that start with one of these are not inspected
	ExcludedRules []string //IDs of rules that are ignored, as shown in the security events
	BanAttackers  bool     //Ban the client of a clear attack, see isClearAttack
}

// Validate returns an error if the config cannot be used, the detection is off if the mode is unknown
func (c Config) Validate() error {
	if c.Mode != ModeOff && c.Mode != ModePreview {
		return fmt.Errorf("unknown threat detection mode %q, use %q or leave it empty", c.Mode, ModePreview)
	}
	if len(c.ExcludedPaths) > maxExclusions || len(c.ExcludedRules) > maxExclusions {
		return fmt.Errorf("at most %d paths and %d rules can be excluded", maxExclusions, maxExclusions)
	}
	for _, excluded := range c.ExcludedPaths {
		if !strings.HasPrefix(excluded, "/") || len(excluded) > maxPathLength || strings.ContainsAny(excluded, "?#*") {
			return fmt.Errorf("invalid path %q, it has to start with / and cannot contain a query or wildcard", excluded)
		}
	}
	for _, id := range c.ExcludedRules {
		if !slices.Contains(secretRules, id) && !owaspRuleID.MatchString(id) {
			return fmt.Errorf("unknown rule %q, use an ID of a security event such as 942100 or %s", id, ruleCard)
		}
	}
	return nil
}

// Normalized returns the config without empty entries, duplicates and surrounding spaces
func (c Config) Normalized() Config {
	tidy := func(values []string) []string {
		result := []string{}
		for _, value := range values {
			if value = strings.TrimSpace(value); value != "" && !slices.Contains(result, value) {
				result = append(result, value)
			}
		}
		return result
	}
	c.ExcludedPaths, c.ExcludedRules = tidy(c.ExcludedPaths), tidy(c.ExcludedRules)
	return c
}

// excludesPath also checks the path without dot segments, or a request to /static/../admin
// would not be inspected if /static/ is excluded
func (c Config) excludesPath(requested string) bool {
	resolved := path.Clean("/" + requested)
	if strings.HasSuffix(requested, "/") && resolved != "/" {
		resolved += "/"
	}
	return slices.ContainsFunc(c.ExcludedPaths, func(prefix string) bool {
		return strings.HasPrefix(requested, prefix) && strings.HasPrefix(resolved, prefix)
	})
}

// Enabled tells if the traffic of the host is inspected
func (c Config) Enabled() bool {
	return c.Mode == ModePreview
}

// Threat is something found in a request or response. Fields that are likely
// secret are hidden
type Threat struct {
	Outgoing bool //Found in the response
	Critical bool
	Ban      bool   //The client has to be banned
	Rule     string //What was found, e.g. "SQL injection"
	Detail   string //The signatures
	Findings []secevents.Finding
	Sent     *secevents.Request  //Details of the request
	Response *secevents.Response //nil if the upstream did not answer the request
	Request  *http.Request       //As received from the client, without the body
	ClientIP string
	//What was attacked and how, for the first threat of a request. Requests that only differ in
	//their values have the same probe
	Probe string
}

// Detector inspects copies of the traffic. It is safe for concurrent use, a nil Detector does nothing
type Detector struct {
	onThreat func(Threat)
	log      func(message string, err error)

	start sync.Once
	//Attacks count more than leaks, so many large responses must not displace the requests
	jobs             chan func()
	responseJobs     chan func()
	dropped          atomic.Int64
	droppedResponses atomic.Int64
	//Time of the last report about dropped inspections, in Unix nanoseconds
	reported atomic.Int64
}

// New creates a Detector. onThreat is called from background workers, which are started on first use
func New(onThreat func(Threat), log func(message string, err error)) *Detector {
	return &Detector{onThreat: onThreat, log: log, jobs: make(chan func(), queueLength), responseJobs: make(chan func(), responseQueueLength)}
}

// submit queues the inspection of a request, or drops it if the workers cannot keep up
func (d *Detector) submit(job func()) {
	d.enqueue(d.jobs, &d.dropped, job)
}

// submitResponse does the same for a response
func (d *Detector) submitResponse(job func()) {
	d.enqueue(d.responseJobs, &d.droppedResponses, job)
}

func (d *Detector) enqueue(queue chan func(), dropped *atomic.Int64, job func()) {
	d.start.Do(func() {
		//Leave half of the CPU to the proxy itself
		for range max(1, runtime.GOMAXPROCS(0)/2) {
			go d.work()
		}
	})
	select {
	case queue <- job:
	default:
		dropped.Add(1)
	}
}

// work runs the queued inspections, those of requests first
func (d *Detector) work() {
	for turn := 1; ; turn++ {
		preferred := d.jobs
		if turn%responseTurn == 0 {
			preferred = d.responseJobs
		}
		select {
		case job := <-preferred:
			d.run(job)
			continue
		default:
		}
		select {
		case job := <-d.jobs:
			d.run(job)
		case job := <-d.responseJobs:
			d.run(job)
		}
	}
}

func (d *Detector) run(job func()) {
	defer func() {
		//A bug in a rule must not take down the proxy
		if problem := recover(); problem != nil {
			d.log("Inspection failed", fmt.Errorf("panic: %v", problem))
		}
	}()
	job()

	last, now := d.reported.Load(), time.Now().UnixNano()
	if d.dropped.Load()+d.droppedResponses.Load() > 0 && now-last > int64(dropReportPause) && d.reported.CompareAndSwap(last, now) {
		d.log(fmt.Sprintf("Too much traffic, %d requests and %d responses were not inspected", d.dropped.Swap(0), d.droppedResponses.Swap(0)), nil)
	}
}

// Inspection follows a request and its response
type Inspection struct {
	detector    *Detector
	request     *http.Request //Copy, forwarding a request changes its URL, Host and headers
	clientIP    string
	config      Config
	clean       exploits.CleanSets
	body        *capture //nil if the request body is not inspected
	started     time.Time
	requestOnce sync.Once
	describe    func() *secevents.Request //Set by inspectRequest
}

type contextKey struct{}

// Begin starts the inspection of a request, unless the config excludes it. The returned request has to be used from there on,
// and Finish has to be called when it is handled. clean is what the WAF rules already found out about this request
func (d *Detector) Begin(r *http.Request, clientIP string, config Config, clean exploits.CleanSets) (*http.Request, *Inspection) {
	if d == nil || !config.Enabled() || config.excludesPath(r.URL.Path) {
		return r, nil
	}
	snapshot := r.Clone(context.Background())
	snapshot.Body = nil
	inspection := &Inspection{detector: d, request: snapshot, clientIP: clientIP, config: config, clean: clean, started: time.Now()}

	if r.Header.Get("Upgrade") != "" {
		//The connection can stay open for hours
		inspection.inspectRequest(nil)
	}
	r = r.WithContext(context.WithValue(r.Context(), contextKey{}, inspection))
	if r.Body != nil && r.Body != http.NoBody && exploits.CanInspectBody(r.Header.Get("Content-Type")) {
		inspection.body = &capture{ReadCloser: r.Body, limit: exploits.MaxInspectedRequestBody}
		r.Body = inspection.body
	}
	return r, inspection
}

// Finish inspects the request if it did not reach an upstream
func (i *Inspection) Finish() {
	if i != nil {
		i.inspectRequest(nil)
	}
}

// inspectRequest queues the inspection of the request with the part of the body read until now.
// response is nil if the upstream did not answer
func (i *Inspection) inspectRequest(response *secevents.Response) {
	i.requestOnce.Do(func() {
		var body []byte
		if i.body != nil {
			body = i.body.stop()
		}
		//Only needed if something is found, by the request or its response
		i.describe = sync.OnceValue(func() *secevents.Request { return exploits.DescribeRequest(i.request, body) })
		i.detector.submit(func() {
			signatures, err := exploits.MatchRequestThreats(i.request, body, i.clean)
			i.report(false, response, signatures, err)
			i.reportScript(response, body, len(signatures) == 0)
		})
	})
}

// ResponseHook returns the function to call with the upstream response of a request that
// was returned by Begin, or nil if the request is not inspected
func ResponseHook(r *http.Request) func(*http.Response) {
	inspection, _ := r.Context().Value(contextKey{}).(*Inspection)
	if inspection == nil {
		return nil
	}
	return inspection.observeResponse
}

func (i *Inspection) observeResponse(res *http.Response) {
	contentType := res.Header.Get("Content-Type")
	response := &secevents.Response{StatusCode: res.StatusCode, ContentType: contentType, Size: res.ContentLength,
		Duration: time.Since(i.started).Milliseconds(), Headers: exploits.DescribeResponseHeaders(res.Header)}
	if res.Request != nil && res.Request.URL != nil {
		response.Upstream = res.Request.URL.Host
	}
	i.inspectRequest(response)
	i.reportDump(response)

	encoding := res.Header.Get("Content-Encoding")
	if res.Body == nil || res.Body == http.NoBody || res.ContentLength == 0 || !mayBeText(contentType) {
		return
	}
	if _, supported := exploits.DecompressResponse(nil, encoding); !supported {
		return
	}
	res.Body = &capture{ReadCloser: res.Body, limit: exploits.MaxInspectedResponseBody, done: func(body []byte) {
		i.detector.submitResponse(func() { i.inspectResponse(response, encoding, body) })
	}}
}

// reportScript sends a threat if the request tests or attacks a script console. The OWASP rules do
// not know Groovy. first tells that no other threat of the request was sent, see Threat.Probe
func (i *Inspection) reportScript(response *secevents.Response, body []byte, first bool) {
	verdict, _ := exploits.InspectScriptConsole(i.request, body)
	if verdict == exploits.ScriptUnknown || slices.Contains(i.config.ExcludedRules, ruleConsole) {
		return
	}
	threat := Threat{Rule: "Script console", Response: response, Critical: verdict == exploits.ScriptAttack}
	message := "a script tests if the console runs it"
	if threat.Critical {
		message = "a script reads accounts or secrets of the server"
		threat.Ban = i.config.BanAttackers
	}
	threat.Detail = "Rule " + ruleConsole + ": " + message
	threat.Findings = []secevents.Finding{{Rule: ruleConsole, Message: message, Location: "Parameter script"}}
	if first {
		threat.Probe = ruleConsole + " " + i.request.URL.Path
	}
	i.send(threat)
}

// reportDump sends a threat if a database dump is downloaded. It is usually compressed, so its
// content is not inspected. A page with such a name, e.g. of a single page application, is no dump
func (i *Inspection) reportDump(response *secevents.Response) {
	mediaType, _, _ := mime.ParseMediaType(response.ContentType)
	if i.request.Method != http.MethodGet || response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent ||
		mediaType == "text/html" || !exploits.IsDatabaseDump(i.request.URL.Path) || slices.Contains(i.config.ExcludedRules, ruleDump) {
		return
	}
	message := "a database dump was downloaded"
	i.detector.submit(func() {
		i.send(Threat{Outgoing: true, Critical: true, Rule: "Database dump", Response: response, Detail: "Rule " + ruleDump + ": " + message,
			Findings: []secevents.Finding{{Rule: ruleDump, Message: message, Location: "Path"}}})
	})
}

func (i *Inspection) inspectResponse(response *secevents.Response, encoding string, body []byte) {
	text, _ := exploits.DecompressResponse(body, encoding)
	if len(text) == 0 {
		return
	}
	if !isText(response.ContentType) && !strings.HasPrefix(http.DetectContentType(text), "text/") {
		return
	}
	signatures, err := exploits.MatchResponseLeaks(response.StatusCode, text)
	i.report(true, response, signatures, err)
	for _, secret := range findSecrets(text) {
		if !slices.Contains(i.config.ExcludedRules, secret.id) {
			i.send(Threat{Outgoing: true, Critical: secret.critical, Rule: secret.name, Response: response,
				Detail: "Rule " + secret.id + ": " + secret.detail,
				Findings: []secevents.Finding{{Rule: secret.id, Message: secret.detail,
					Location: exploits.BodyPosition(text, secret.start), Match: secret.masked}}})
		}
	}
}

// report sends one threat for each category of the signatures
func (i *Inspection) report(outgoing bool, response *secevents.Response, signatures []exploits.Signature, err error) {
	if err != nil {
		i.detector.log("Unable to inspect the traffic of "+i.request.Host, err)
	}
	threats := []*Threat{}
	ruleIDs := map[string][]string{}
	for _, signature := range signatures {
		id := strconv.Itoa(signature.ID)
		if slices.Contains(i.config.ExcludedRules, id) {
			continue
		}
		index := slices.IndexFunc(threats, func(threat *Threat) bool { return threat.Rule == signature.Category })
		if index == -1 {
			index = len(threats)
			threats = append(threats, &Threat{Outgoing: outgoing, Rule: signature.Category, Response: response})
		}
		threats[index].Critical = threats[index].Critical || signature.Critical
		if !slices.Contains(ruleIDs[signature.Category], id) {
			ruleIDs[signature.Category] = append(ruleIDs[signature.Category], id)
		}
		threats[index].Findings = append(threats[index].Findings, secevents.Finding{Rule: id, Message: signature.Message,
			Location: signature.Location, Match: signature.Match, Hidden: signature.Hidden})
	}
	if len(threats) > 0 && !outgoing {
		threats[0].Probe = probeOf(i.request.URL.Path, threats)
	}
	for _, threat := range threats {
		ids := ruleIDs[threat.Rule]
		threat.Detail = "OWASP rule " + strings.Join(ids[:min(len(ids), maxListedRuleIDs)], ", ")
		if len(ids) > maxListedRuleIDs {
			threat.Detail += fmt.Sprintf(" and %d more", len(ids)-maxListedRuleIDs)
		}
		threat.Ban = i.config.BanAttackers && !outgoing && isClearAttack(signatures, threat.Rule, i.config.ExcludedRules)
		i.send(*threat)
	}
}

// probeOf returns the rules and places that matched. The path is left out for cookies and headers: a
// browser sends them with every request, so a false positive would look like an attack on every page
func probeOf(path string, threats []*Threat) string {
	places := []string{}
	for _, threat := range threats {
		for _, finding := range threat.Findings {
			place := finding.Rule + " " + finding.Location
			if !strings.HasPrefix(finding.Location, "Cookie") && !strings.HasPrefix(finding.Location, "Header") {
				place += " " + path
			}
			places = append(places, place)
		}
	}
	slices.Sort(places)
	return strings.Join(slices.Compact(places), "\n")
}

// isClearAttack tells if the signatures of a category are enough to ban a client. A single one
// also matches normal text, such as an SQL query or a path in a support ticket. Script tags
// match several, but are normal in an HTML editor
func isClearAttack(signatures []exploits.Signature, category string, excluded []string) bool {
	if !slices.Contains(exploits.BanCategories, category) {
		return false
	}
	ids := map[int]bool{}
	for _, signature := range signatures {
		if signature.Category == category && signature.Critical && !slices.Contains(excluded, strconv.Itoa(signature.ID)) {
			ids[signature.ID] = true
		}
	}
	return len(ids) >= clearAttackRules || ids[exploits.RuleLog4Shell]
}

func (i *Inspection) send(threat Threat) {
	threat.Request = i.request
	threat.Sent = i.describe()
	threat.ClientIP = i.clientIP
	i.detector.onThreat(threat)
}

// isText tells if the content type is a text format
func isText(contentType string) bool {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	mainType, subType, _ := strings.Cut(mediaType, "/")
	if mainType == "text" {
		return true
	}
	switch subType {
	case "json", "xml", "javascript", "x-javascript", "x-ndjson", "yaml", "x-yaml", "x-pem-file", "sql":
		return mainType == "application"
	}
	return strings.HasSuffix(subType, "+json") || mainType == "application" && strings.HasSuffix(subType, "+xml")
}

// mayBeText also accepts the types servers use for files they do not know, e.g. .env
func mayBeText(contentType string) bool {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	return mediaType == "" || mediaType == "application/octet-stream" || isText(contentType)
}

// capture copies the start of a body while it is read
type capture struct {
	io.ReadCloser
	limit int
	done  func([]byte) //Called once with the copy, when it is complete. Optional

	mutex    sync.Mutex
	copied   []byte
	finished bool
}

func (c *capture) Read(buffer []byte) (int, error) {
	n, err := c.ReadCloser.Read(buffer)
	c.mutex.Lock()
	if !c.finished {
		c.copied = append(c.copied, buffer[:min(n, c.limit-len(c.copied))]...)
	}
	full := len(c.copied) >= c.limit
	c.mutex.Unlock()
	if full || err != nil {
		c.stop()
	}
	return n, err
}

func (c *capture) Close() error {
	c.stop()
	return c.ReadCloser.Close()
}

// stop ends copying and returns the copy
func (c *capture) stop() []byte {
	c.mutex.Lock()
	first := !c.finished
	c.finished = true
	c.mutex.Unlock()
	//Not modified anymore
	if first && c.done != nil {
		c.done(c.copied)
	}
	return c.copied
}
