// Package bragi implements the Corsair Bragi HID protocol spoken by current Corsair
// wireless headsets and their USB receivers.
//
// Requests are 64-byte output reports with ID 0x02: address, command, arguments.
// Replies are input reports with ID 0x01: source, command, status, value.
// Notifications are input reports with ID 0x03: source, type, property, value.
package bragi

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

const (
	reportRequest      = 0x02
	reportReply        = 0x01
	reportNotification = 0x03
	reportSize         = 64
	minInputSize       = 9
	addressBase        = 0x08
)

const (
	cmdSetProperty      byte = 0x01
	cmdGetProperty      byte = 0x02
	cmdCloseHandle      byte = 0x05
	cmdWriteBufferBegin byte = 0x06
	cmdWriteBuffer      byte = 0x07
	cmdReadBuffer       byte = 0x08
	cmdDescribeBuffer   byte = 0x09
	cmdOpenFile         byte = 0x0d
)

// Target selects the device that handles a request.
type Target uint8

const (
	Self       Target = 0 // the USB device: a receiver, or a headset connected by cable
	Subdevice1 Target = 1 // the first wireless subdevice of a receiver
)

// NotificationPropertyValueChange is the notification type sent when a property changes.
const NotificationPropertyValueChange uint8 = 0x01

// Notification is an unsolicited report from the device.
// Property and Value are meaningful for NotificationPropertyValueChange.
type Notification struct {
	Source   Target
	Type     uint8
	Property Property
	Value    uint32
}

// Status is the result code of a request. Non-success values are returned as errors.
type Status uint8

const (
	StatusSuccess                Status = 0x00
	StatusInvalidArgument        Status = 0x01
	StatusInsufficientBufferSize Status = 0x02
	StatusInvalidState           Status = 0x03
	StatusCommandNotSupported    Status = 0x04
	StatusPropertyNotSupported   Status = 0x05
	StatusInvalidDeviceAddress   Status = 0x06
	StatusHardwareError          Status = 0x07
	StatusInvalidOperation       Status = 0x09
	StatusInvalidFirmwareFile    Status = 0x0a
)

var statusNames = map[Status]string{
	StatusSuccess:                "success",
	StatusInvalidArgument:        "invalid argument",
	StatusInsufficientBufferSize: "insufficient buffer size",
	StatusInvalidState:           "invalid state",
	StatusCommandNotSupported:    "command not supported",
	StatusPropertyNotSupported:   "property not supported",
	StatusInvalidDeviceAddress:   "invalid device address",
	StatusHardwareError:          "hardware error",
	StatusInvalidOperation:       "invalid operation",
	StatusInvalidFirmwareFile:    "invalid firmware file",
}

func (s Status) Error() string {
	if name, ok := statusNames[s]; ok {
		return "bragi: " + name
	}
	return fmt.Sprintf("bragi: status %#02x", uint8(s))
}

var (
	// ErrTimeout is returned when the device does not reply in time.
	ErrTimeout = errors.New("bragi: no reply from device")
	// ErrClosed is returned for requests on a closed client.
	ErrClosed = errors.New("bragi: client closed")
)

// Client sends requests to a Bragi device and receives its replies and notifications.
type Client struct {
	transport     io.ReadWriteCloser
	timeout       time.Duration
	mu            sync.Mutex // serializes requests: replies do not identify the request
	replies       chan []byte
	notifications chan Notification
	done          chan struct{}
	readErr       error // set before done is closed
}

// NewClient starts reading reports from transport. Each Read must return one input report
// including its report ID; each Write must accept one output report including its report ID.
func NewClient(transport io.ReadWriteCloser, timeout time.Duration) *Client {
	c := &Client{
		transport:     transport,
		timeout:       timeout,
		replies:       make(chan []byte, 16),
		notifications: make(chan Notification, 64),
		done:          make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *Client) readLoop() {
	defer close(c.done)
	defer close(c.notifications)
	for {
		buf := make([]byte, reportSize)
		n, err := c.transport.Read(buf)
		if err != nil {
			c.readErr = err
			return
		}
		if n < minInputSize {
			continue
		}
		switch buf[0] {
		case reportReply:
			select {
			case c.replies <- buf[:n]:
			default: // nobody is waiting; request() discards stale replies anyway
			}
		case reportNotification:
			note := Notification{
				Source:   Target(buf[1]),
				Type:     buf[2],
				Property: Property(binary.LittleEndian.Uint16(buf[3:5])),
				Value:    binary.LittleEndian.Uint32(buf[5:9]),
			}
			select {
			case c.notifications <- note:
			default: // drop when the consumer lags behind
			}
		}
	}
}

// Notifications returns the channel of device notifications. It is closed when the
// transport fails or the client is closed; Err reports why.
func (c *Client) Notifications() <-chan Notification {
	return c.notifications
}

// Err returns the error that stopped the reader, or nil while it is running.
func (c *Client) Err() error {
	select {
	case <-c.done:
		return c.readErr
	default:
		return nil
	}
}

// Close closes the transport and waits for the reader to stop.
func (c *Client) Close() error {
	err := c.transport.Close()
	<-c.done
	return err
}

// Get reads a property value.
func (c *Client) Get(t Target, p Property) (uint32, error) {
	payload, err := c.GetRaw(t, p)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(payload), nil
}

// GetRaw reads a property and returns the reply bytes that follow the status byte.
func (c *Client) GetRaw(t Target, p Property) ([]byte, error) {
	return c.request(t, cmdGetProperty, binary.LittleEndian.AppendUint16(nil, uint16(p)))
}

// Set writes a property value.
func (c *Client) Set(t Target, p Property, value uint32) error {
	args := binary.LittleEndian.AppendUint16(nil, uint16(p))
	args = binary.LittleEndian.AppendUint32(args, value)
	_, err := c.request(t, cmdSetProperty, args)
	return err
}

// WithHostControl switches each target to host-controlled mode, runs fn, and then restores
// the previous modes in reverse order. Devices reject property writes while self-operated.
func (c *Client) WithHostControl(targets []Target, fn func() error) error {
	var restores []func() error
	var err error
	for _, t := range targets {
		var mode uint32
		if mode, err = c.Get(t, PropOperatingMode); err != nil {
			break
		}
		if mode == ModeHostControlled {
			continue
		}
		if err = c.Set(t, PropOperatingMode, ModeHostControlled); err != nil {
			break
		}
		restores = append(restores, func() error { return c.Set(t, PropOperatingMode, mode) })
	}
	if err == nil {
		err = fn()
	}
	for i := len(restores) - 1; i >= 0; i-- {
		err = errors.Join(err, restores[i]())
	}
	return err
}

// request sends one command and waits for the matching reply.
func (c *Client) request(t Target, cmd byte, args []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.discardReplies()
	frame := make([]byte, reportSize)
	frame[0] = reportRequest
	frame[1] = addressBase | byte(t)
	frame[2] = cmd
	copy(frame[3:], args)
	if _, err := c.transport.Write(frame); err != nil {
		return nil, err
	}

	timer := time.NewTimer(c.timeout)
	defer timer.Stop()
	for {
		select {
		case reply := <-c.replies:
			if reply[1] != byte(t) || reply[2] != cmd {
				continue // reply to another process sharing the device node
			}
			if status := Status(reply[3]); status != StatusSuccess {
				return nil, status
			}
			return reply[4:], nil
		case <-c.done:
			if c.readErr != nil {
				return nil, c.readErr
			}
			return nil, ErrClosed
		case <-timer.C:
			return nil, ErrTimeout
		}
	}
}

// discardReplies drops replies that arrived after an earlier request timed out.
func (c *Client) discardReplies() {
	for {
		select {
		case <-c.replies:
		default:
			return
		}
	}
}
