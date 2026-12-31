// Package discord shows what aria.fm is playing on the listener's Discord
// profile, through the desktop client's local IPC socket: Rich Presence
// (aria.fm-o7x6). It is its own small client, standard library only.
//
// The protocol is frames of a little-endian uint32 opcode, a little-endian
// uint32 length and that many bytes of JSON. A connection opens with a
// handshake naming the application, which Discord answers with READY and
// the signed-in user; SET_ACTIVITY then sets or clears the activity.
package discord

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// Opcodes.
const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
	opPing      = 3
	opPong      = 4
)

// maxFrame bounds a frame read from the socket.
const maxFrame = 1 << 20

func writeFrame(w io.Writer, op uint32, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	buf := make([]byte, 8+len(body))
	binary.LittleEndian.PutUint32(buf[0:4], op)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(body)))
	copy(buf[8:], body)
	_, err = w.Write(buf)
	return err
}

func readFrame(r io.Reader) (op uint32, body []byte, err error) {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	op = binary.LittleEndian.Uint32(head[0:4])
	n := binary.LittleEndian.Uint32(head[4:8])
	if n > maxFrame {
		return 0, nil, fmt.Errorf("discord: a frame of %d bytes", n)
	}
	body = make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return op, body, nil
}

// message is a frame's JSON, for the fields this client reads.
type message struct {
	Cmd   string          `json:"cmd"`
	Evt   *string         `json:"evt"`
	Nonce string          `json:"nonce"`
	Data  json.RawMessage `json:"data"`
	// A close frame's.
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// User is the Discord account the client is signed in to.
type User struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
}

// Name is what Discord shows the account as.
func (u User) Name() string {
	if u.GlobalName != "" {
		return u.GlobalName
	}
	return u.Username
}

// ErrRejected is Discord refusing the handshake, most often for an
// application id it does not know.
var ErrRejected = errors.New("discord: refused this application")

// deadliner is a connection that can be given a deadline (a Unix socket;
// a Windows pipe opened as a file cannot).
type deadliner interface{ SetDeadline(time.Time) error }

// conn is one IPC connection, used by one goroutine at a time: every call
// writes a frame and reads until its answer.
type conn struct {
	rw   io.ReadWriteCloser
	user User
}

const ioTimeout = 5 * time.Second

func (c *conn) deadline() {
	if d, ok := c.rw.(deadliner); ok {
		_ = d.SetDeadline(time.Now().Add(ioTimeout))
	}
}

// handshake opens the connection for clientID and waits for READY.
func handshake(rw io.ReadWriteCloser, clientID string) (*conn, error) {
	c := &conn{rw: rw}
	c.deadline()
	if err := writeFrame(rw, opHandshake, map[string]any{"v": 1, "client_id": clientID}); err != nil {
		return nil, err
	}
	for {
		op, body, err := readFrame(rw)
		if err != nil {
			return nil, err
		}
		var m message
		_ = json.Unmarshal(body, &m)
		switch op {
		case opClose:
			return nil, fmt.Errorf("%w: %d %s", ErrRejected, m.Code, m.Message)
		case opPing:
			_ = writeFrame(rw, opPong, json.RawMessage(body))
		case opFrame:
			if m.Evt != nil && *m.Evt == "READY" {
				var ready struct {
					User User `json:"user"`
				}
				_ = json.Unmarshal(m.Data, &ready)
				c.user = ready.User
				return c, nil
			}
			if m.Evt != nil && *m.Evt == "ERROR" {
				return nil, fmt.Errorf("%w: %s", ErrRejected, string(m.Data))
			}
		}
	}
}

func nonce() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// setActivity sets a (nil clears it) for pid and waits for Discord's
// answer.
func (c *conn) setActivity(pid int, a *Activity) error {
	n := nonce()
	args := map[string]any{"pid": pid}
	if a != nil {
		args["activity"] = a
	}
	c.deadline()
	if err := writeFrame(c.rw, opFrame, map[string]any{"cmd": "SET_ACTIVITY", "args": args, "nonce": n}); err != nil {
		return err
	}
	for {
		op, body, err := readFrame(c.rw)
		if err != nil {
			return err
		}
		var m message
		_ = json.Unmarshal(body, &m)
		switch op {
		case opClose:
			return fmt.Errorf("discord closed the connection: %d %s", m.Code, m.Message)
		case opPing:
			_ = writeFrame(c.rw, opPong, json.RawMessage(body))
		case opFrame:
			if m.Nonce != n {
				continue
			}
			if m.Evt != nil && *m.Evt == "ERROR" {
				return fmt.Errorf("discord refused the activity: %s", string(m.Data))
			}
			return nil
		}
	}
}

func (c *conn) close() { _ = c.rw.Close() }
