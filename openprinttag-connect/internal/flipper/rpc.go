package flipper

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// DefaultRequestTimeout applies to RPC requests whose context has no deadline.
const DefaultRequestTimeout = 10 * time.Second

// Message is one decoded PB_Main message.
type Message struct {
	CommandID uint32
	Status    uint64
	HasNext   bool
	Fields    pbFields
	// Parts holds the earlier has_next=true parts of a multi-part answer
	// (only set on the final message returned by Request).
	Parts []*Message
}

// Content returns the LEN payload of a content field (nil if absent).
func (m *Message) Content(field int) []byte { return m.Fields.bytes(field) }

// RPC is a Flipper RPC session on top of a Transport.
type RPC struct {
	t   Transport
	log *slog.Logger

	mu       sync.Mutex
	nextID   uint32
	pending  map[uint32]chan *Message
	partials map[uint32][]*Message

	writeMu sync.Mutex

	exchange chan []byte
	appState chan uint64

	done chan struct{}
	err  error // set before done is closed
}

// NewRPC starts an RPC session on an open transport. The RPC owns the
// transport from now on; Close closes it.
func NewRPC(t Transport) *RPC {
	r := &RPC{
		t:        t,
		log:      slog.Default().With("component", "flipper", "transport", t.Name()),
		nextID:   1,
		pending:  map[uint32]chan *Message{},
		partials: map[uint32][]*Message{},
		exchange: make(chan []byte, 256),
		appState: make(chan uint64, 16),
		done:     make(chan struct{}),
	}
	go r.readLoop()
	return r
}

// Name is the transport description, e.g. "USB COM7".
func (r *RPC) Name() string { return r.t.Name() }

// Done is closed when the session ended (disconnect or Close).
func (r *RPC) Done() <-chan struct{} { return r.done }

// Err tells why the session ended: ErrClosed after Close, otherwise an error
// wrapping ErrDisconnected. Nil while the session is alive.
func (r *RPC) Err() error {
	select {
	case <-r.done:
		return r.err
	default:
		return nil
	}
}

// Close ends the session and closes the transport.
func (r *RPC) Close() error {
	err := r.t.Close()
	<-r.done
	return err
}

func (r *RPC) readLoop() {
	var dec frameDecoder
	for {
		select {
		case data := <-r.t.Recv():
			r.onBytes(&dec, data)
		case <-r.t.Done():
			// deliver what is already queued
		drain:
			for {
				select {
				case data := <-r.t.Recv():
					r.onBytes(&dec, data)
				default:
					break drain
				}
			}
			err := r.t.Err()
			if err == nil {
				r.err = ErrClosed
			} else {
				r.err = fmt.Errorf("%w (%v)", ErrDisconnected, err)
			}
			r.mu.Lock()
			r.pending = map[uint32]chan *Message{}
			r.partials = map[uint32][]*Message{}
			r.mu.Unlock()
			close(r.done)
			return
		}
	}
}

func (r *RPC) onBytes(dec *frameDecoder, data []byte) {
	msgs, err := dec.feed(data)
	for _, m := range msgs {
		f, perr := pbParse(m)
		if perr != nil {
			r.log.Warn("bad RPC message", "err", perr)
			continue
		}
		r.dispatch(f)
	}
	if err != nil {
		r.log.Warn("RPC stream out of sync, buffer dropped", "err", err)
	}
}

func (r *RPC) dispatch(f pbFields) {
	m := &Message{
		CommandID: uint32(f.uint(fCommandID)),
		Status:    f.uint(fCommandStatus),
		HasNext:   f.uint(fHasNext) != 0,
		Fields:    f,
	}
	if m.CommandID == 0 && f.has(fAppDataExchange) {
		inner, err := pbParse(f.bytes(fAppDataExchange))
		if err != nil {
			r.log.Warn("bad DataExchange message", "err", err)
			return
		}
		data := inner.bytes(1)
		if data == nil {
			data = []byte{}
		}
		select {
		case r.exchange <- data:
		default:
			r.log.Warn("data exchange queue full, message dropped")
		}
		return
	}
	if f.has(fAppStateResponse) {
		inner, err := pbParse(f.bytes(fAppStateResponse))
		if err == nil {
			select {
			case r.appState <- inner.uint(1):
			default:
				r.log.Warn("app state queue full, message dropped")
			}
		}
		if m.CommandID == 0 {
			return
		}
	}
	r.mu.Lock()
	ch, ok := r.pending[m.CommandID]
	if !ok {
		r.mu.Unlock()
		return
	}
	if m.HasNext {
		r.partials[m.CommandID] = append(r.partials[m.CommandID], m)
		r.mu.Unlock()
		return
	}
	m.Parts = r.partials[m.CommandID]
	delete(r.partials, m.CommandID)
	delete(r.pending, m.CommandID)
	r.mu.Unlock()
	ch <- m // buffered, exactly one final message per id
}

// write sends one framed message; writes are serialized.
func (r *RPC) write(frame []byte) error {
	r.writeMu.Lock()
	defer r.writeMu.Unlock()
	return r.t.Write(frame)
}

func withDefaultTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}

// Request sends a PB_Main with the given content field and waits for the
// final answer with the same command_id. A non-OK status is returned as
// *RPCError together with the message.
func (r *RPC) Request(ctx context.Context, field int, content []byte) (*Message, error) {
	if err := r.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := withDefaultTimeout(ctx, DefaultRequestTimeout)
	defer cancel()

	ch := make(chan *Message, 1)
	r.mu.Lock()
	id := r.nextID
	r.nextID = r.nextID%0xFFFFFF + 1
	r.pending[id] = ch
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.pending, id)
		delete(r.partials, id)
		r.mu.Unlock()
	}()

	if err := r.write(mainMessage(id, field, content)); err != nil {
		if e := r.Err(); e != nil {
			return nil, e
		}
		return nil, fmt.Errorf("%w (%v)", ErrDisconnected, err)
	}
	select {
	case m := <-ch:
		if m.Status != StatusOK {
			return m, &RPCError{Status: m.Status}
		}
		return m, nil
	case <-r.done:
		return nil, r.err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ErrTimeout
		}
		return nil, ctx.Err()
	}
}

// Ping sends a system ping and waits for the answer.
func (r *RPC) Ping(ctx context.Context) error {
	_, err := r.Request(ctx, fPingRequest, pbBytes(nil, 1, []byte("opt")))
	return err
}

// AppStart asks the loader to start an app (path of a .fap or built-in name).
func (r *RPC) AppStart(ctx context.Context, name, args string) error {
	c := pbBytes(nil, 1, []byte(name))
	c = pbBytes(c, 2, []byte(args))
	_, err := r.Request(ctx, fAppStartRequest, c)
	return err
}

// AppExit asks the running RPC-controlled app to exit.
func (r *RPC) AppExit(ctx context.Context) error {
	_, err := r.Request(ctx, fAppExitRequest, nil)
	return err
}

// AppLocked reports whether the loader is locked (another app is running).
func (r *RPC) AppLocked(ctx context.Context) (bool, error) {
	m, err := r.Request(ctx, fAppLockStatusRequest, nil)
	if err != nil {
		return false, err
	}
	inner, err := pbParse(m.Content(fAppLockStatusResponse))
	if err != nil {
		return false, err
	}
	return inner.uint(1) != 0, nil
}

// DesktopLocked reports whether the Flipper desktop is locked (PIN / lock
// screen). The firmware answers OK when locked and ERROR when unlocked.
func (r *RPC) DesktopLocked(ctx context.Context) (bool, error) {
	_, err := r.Request(ctx, fDesktopIsLockedRequest, nil)
	if err == nil {
		return true, nil
	}
	if st, ok := statusOf(err); ok && st == StatusError {
		return false, nil
	}
	return false, err
}

// DataExchange sends a data blob to the running app.
func (r *RPC) DataExchange(ctx context.Context, data []byte) error {
	_, err := r.Request(ctx, fAppDataExchange, pbBytes(nil, 1, data))
	return err
}

// Exchange returns the queue of data blobs sent by the app (unsolicited
// DataExchange messages).
func (r *RPC) Exchange() <-chan []byte { return r.exchange }

// AppStates returns the queue of AppStateResponse values (AppStarted,
// AppClosed).
func (r *RPC) AppStates() <-chan uint64 { return r.appState }

// drain empties the exchange and app state queues.
func (r *RPC) drain() {
	for {
		select {
		case <-r.exchange:
		case <-r.appState:
		default:
			return
		}
	}
}
