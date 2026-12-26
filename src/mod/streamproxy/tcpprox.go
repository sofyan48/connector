package streamproxy

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	proxyproto "github.com/pires/go-proxyproto"
)

func isValidIP(ip string) bool {
	parsedIP := net.ParseIP(ip)
	return parsedIP != nil
}

func isValidPort(port string) bool {
	portInt, err := strconv.Atoi(port)
	if err != nil {
		return false
	}

	if portInt < 1 || portInt > 65535 {
		return false
	}

	return true
}

func (c *ProxyRelayInstance) connCopy(conn1 net.Conn, conn2 net.Conn, wg *sync.WaitGroup, accumulator *int64) {
	defer wg.Done()
	n, _ := io.Copy(conn1, conn2)
	atomic.AddInt64(accumulator, n) //Shared by all connections of this instance
	// Close both ends whether the copy ended with EOF or an error (e.g. the other
	// direction already closed the socket), so the opposite copy returns too.
	conn1.Close()
	conn2.Close()
	c.LogMsg("[←] close the connect at local:["+conn1.LocalAddr().String()+"] and remote:["+conn1.RemoteAddr().String()+"]", nil)
}

func WriteProxyProtocolHeader(dst net.Conn, src net.Conn, version ProxyProtocolVersion) error {
	clientAddr, ok1 := src.RemoteAddr().(*net.TCPAddr)
	proxyAddr, ok2 := src.LocalAddr().(*net.TCPAddr)
	if !ok1 || !ok2 {
		return errors.New("invalid TCP address for proxy protocol")
	}

	header := proxyproto.Header{
		Version:           byte(convertProxyProtocolVersionToInt(version)),
		Command:           proxyproto.PROXY,
		TransportProtocol: proxyproto.TCPv4,
		SourceAddr:        clientAddr,
		DestinationAddr:   proxyAddr,
	}

	_, err := header.WriteTo(dst)
	return err
}

func (c *ProxyRelayInstance) forward(conn1 net.Conn, conn2 net.Conn, aTob *int64, bToa *int64) {
	msg := fmt.Sprintf("[+] start transmit. [%s],[%s] <-> [%s],[%s]",
		conn1.LocalAddr().String(), conn1.RemoteAddr().String(),
		conn2.LocalAddr().String(), conn2.RemoteAddr().String())
	c.LogMsg(msg, nil)

	var wg sync.WaitGroup
	wg.Add(2)
	go c.connCopy(conn1, conn2, &wg, aTob)
	go c.connCopy(conn2, conn1, &wg, bToa)
	wg.Wait()
}

// tcpDialTimeout limits how long a client waits for an unreachable target
const tcpDialTimeout = 10 * time.Second

// Delays between retries after a failed accept or read, see retryBackoff
const (
	minRetryDelay = 5 * time.Millisecond
	maxRetryDelay = time.Second
)

// retryBackoff slows down a listener loop that keeps failing, e.g. because the
// process is out of file descriptors. Without it the loop would use a full CPU core
type retryBackoff struct {
	delay time.Duration
}

func (b *retryBackoff) wait() {
	b.delay = min(max(b.delay*2, minRetryDelay), maxRetryDelay)
	time.Sleep(b.delay)
}

func (b *retryBackoff) reset() {
	b.delay = 0
}

// allowConnection checks the access control policy for a new TCP connection
func (c *ProxyRelayInstance) allowConnection(conn net.Conn) bool {
	if _, ok := conn.RemoteAddr().(*net.TCPAddr); !ok {
		return true
	}
	if accessRule := c.getEffectiveAccessRule(); accessRule != nil {
		return accessRule.AllowConnectionAccess(conn)
	}
	return c.parent.Options.AccessControlHandler(conn)
}

// serveTCP handles one accepted connection until it is closed
func (c *ProxyRelayInstance) serveTCP(conn net.Conn, targetAddress string) {
	if !c.allowConnection(conn) {
		conn.Close()
		c.LogMsg("[x] Connection from "+conn.RemoteAddr().String()+" rejected by access control policy", nil)
		return
	}
	c.LogMsg("[√] accept a new client. remote address:["+conn.RemoteAddr().String()+"], local address:["+conn.LocalAddr().String()+"]", nil)

	c.LogMsg("[+] start connect host:["+targetAddress+"]", nil)
	target, err := net.DialTimeout("tcp", targetAddress, tcpDialTimeout)
	if err != nil {
		// temporarily unavailable, don't use fatal.
		conn.Close()
		c.LogMsg("[x] connect target address ["+targetAddress+"] failed, closed the connection of ["+conn.RemoteAddr().String()+"]", err)
		return
	}
	c.LogMsg("[→] connect target address ["+targetAddress+"] success.", nil)

	if c.ProxyProtocolVersion != ProxyProtocolDisabled {
		c.LogMsg("[+] write proxy protocol header to target address ["+targetAddress+"]", nil)
		if err := WriteProxyProtocolHeader(target, conn, c.ProxyProtocolVersion); err != nil {
			target.Close()
			conn.Close()
			c.LogMsg("[x] Write proxy protocol header failed, closed the connection of ["+conn.RemoteAddr().String()+"]", err)
			return
		}
	}

	c.forward(target, conn, c.aTobAccumulatedByteTransfer, c.bToaAccumulatedByteTransfer)
}

func startListener(address string) (net.Listener, error) {
	log.Println("[+]", "try to start server on:["+address+"]")
	server, err := net.Listen("tcp", address)
	if err != nil {
		return nil, errors.New("listen address [" + address + "] faild")
	}
	log.Println("[√]", "start listen at address:["+address+"]")
	return server, nil
}

/*
	Forwarder Functions
*/

/*
portA -> server
server -> portB
*/
func (c *ProxyRelayInstance) Port2host(allowPort string, targetAddress string, stopChan chan bool) error {
	listenerStartingAddr := allowPort
	if isValidPort(allowPort) {
		//number only, e.g. 8080
		listenerStartingAddr = "0.0.0.0:" + allowPort
	} else if strings.HasPrefix(allowPort, ":") && isValidPort(allowPort[1:]) {
		//port number starting with :, e.g. :8080
		listenerStartingAddr = "0.0.0.0" + allowPort
	}

	server, err := startListener(listenerStartingAddr)
	if err != nil {
		return err
	}

	targetAddress = strings.TrimSpace(targetAddress)

	//Start stop handler
	go func() {
		<-stopChan
		c.LogMsg("[x] Received stop signal. Exiting Port to Host forwarder", nil)
		server.Close()
	}()

	//Start blocking loop for accepting connections. Everything that depends on
	//a client runs in its own goroutine, so one client cannot hold up the others
	retry := retryBackoff{}
	for {
		conn, err := server.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				//Terminate by stop chan. Exit listener loop
				return nil
			}
			c.LogMsg("[x] Unable to accept a connection, retrying", err)
			retry.wait()
			continue
		}
		retry.reset()
		go c.serveTCP(conn, targetAddress)
	}
}
