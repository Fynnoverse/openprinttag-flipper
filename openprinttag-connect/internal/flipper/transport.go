package flipper

import "sync"

// Transport is a byte pipe to a Flipper RPC session.
//
// Received bytes are delivered on Recv in arrival order. Done is closed when
// the transport goes away (Close, unplug, BLE link loss); Err then tells why
// (nil after a regular Close). Recv is never closed.
type Transport interface {
	Write(p []byte) error
	Recv() <-chan []byte
	Done() <-chan struct{}
	Err() error
	Close() error
	Name() string
}

// pipe implements the receive side shared by the transports.
type pipe struct {
	rx   chan []byte
	done chan struct{}
	once sync.Once
	mu   sync.Mutex
	err  error
}

func newPipe() *pipe {
	return &pipe{rx: make(chan []byte, 256), done: make(chan struct{})}
}

// deliver hands a copy of data to the reader; data is dropped after shutdown.
func (p *pipe) deliver(data []byte) {
	if len(data) == 0 {
		return
	}
	c := make([]byte, len(data))
	copy(c, data)
	select {
	case p.rx <- c:
	case <-p.done:
	}
}

// shutdown marks the pipe as finished with err (nil = regular close). The
// first call wins.
func (p *pipe) shutdown(err error) {
	p.once.Do(func() {
		p.mu.Lock()
		p.err = err
		p.mu.Unlock()
		close(p.done)
	})
}

func (p *pipe) Recv() <-chan []byte   { return p.rx }
func (p *pipe) Done() <-chan struct{} { return p.done }

func (p *pipe) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (p *pipe) closed() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}
