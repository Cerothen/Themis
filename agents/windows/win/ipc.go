package win

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
)

// message goes over the pipe between the service and a helper, one per line.
type message struct {
	ID   uint64          `json:"id,omitempty"` // of a question, and of its answer
	Kind string          `json:"kind,omitempty"`
	Err  string          `json:"err,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// wire is one end of the pipe.
type wire struct {
	conn   io.ReadWriteCloser
	handle func(kind string, data json.RawMessage) (any, error)

	writing sync.Mutex
	mu      sync.Mutex
	next    uint64
	waiting map[uint64]chan message
	gone    chan struct{}
	once    sync.Once
}

var errGone = errors.New("the helper is gone")

const maxMessage = 32 << 20

func newWire(c io.ReadWriteCloser, handle func(string, json.RawMessage) (any, error)) *wire {
	return &wire{conn: c, handle: handle, waiting: map[uint64]chan message{}, gone: make(chan struct{})}
}

func (w *wire) close() {
	w.once.Do(func() { close(w.gone); _ = w.conn.Close() })
}

// listen reads until the other end is gone. Requests are handled one after another, in order.
func (w *wire) listen() {
	defer w.close()
	work := make(chan message, 64)
	defer close(work)
	go func() {
		for m := range work {
			v, err := w.handle(m.Kind, m.Data)
			if m.ID == 0 {
				continue
			}
			a := message{ID: m.ID}
			if err != nil {
				a.Err = err.Error()
			} else if a.Data, err = json.Marshal(v); err != nil {
				a.Err = err.Error()
			}
			_ = w.write(a)
		}
	}()
	s := bufio.NewScanner(w.conn)
	s.Buffer(make([]byte, 64<<10), maxMessage)
	for s.Scan() {
		var m message
		if json.Unmarshal(s.Bytes(), &m) != nil {
			return
		}
		if m.Kind != "" {
			select {
			case work <- m:
			case <-w.gone:
				return
			}
			continue
		}
		w.mu.Lock()
		c := w.waiting[m.ID]
		delete(w.waiting, m.ID)
		w.mu.Unlock()
		if c != nil {
			c <- m
		}
	}
}

func (w *wire) write(m message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	w.writing.Lock()
	defer w.writing.Unlock()
	if _, err := w.conn.Write(append(b, '\n')); err != nil {
		w.close()
		return errGone
	}
	return nil
}

// tell sends something that needs no answer.
func (w *wire) tell(kind string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return w.write(message{Kind: kind, Data: b})
}

// ask waits for the answer, which goes into out unless that is nil.
func (w *wire) ask(kind string, data, out any, limit time.Duration) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	c := make(chan message, 1)
	w.mu.Lock()
	w.next++
	id := w.next
	w.waiting[id] = c
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.waiting, id)
		w.mu.Unlock()
	}()
	if err := w.write(message{ID: id, Kind: kind, Data: b}); err != nil {
		return err
	}
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case m := <-c:
		if m.Err != "" {
			return errors.New(m.Err)
		}
		if out != nil {
			return json.Unmarshal(m.Data, out)
		}
		return nil
	case <-w.gone:
		return errGone
	case <-t.C:
		return errors.New("the helper didn't answer")
	}
}

// What the two say to each other.

// report is what a helper sees, sent every second and when the program in front changes.
type report struct {
	PID     uint32 `json:"pid"` // of the program in front; 0 for none
	Own     bool   `json:"own"` // one of our pages is in front
	Idle    int64  `json:"idle"`
	URL     string `json:"url,omitempty"`
	Lang    string `json:"lang"`
	Covered bool   `json:"covered"`
	Worn    bool   `json:"worn"` // plays to headphones
}

type showPage struct {
	URL string `json:"url"`
	// Text stands on the cover while, or if, the page can't be shown.
	Text  string `json:"text"`
	Cover bool   `json:"cover"`
}

type notice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type launch struct {
	File  string `json:"file"`
	Args  string `json:"args,omitempty"`
	Store bool   `json:"store,omitempty"` // File is "family!id"
}
