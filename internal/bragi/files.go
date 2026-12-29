package bragi

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// FileID identifies a file in device storage.
type FileID uint16

// Well-known files.
const (
	// FileStoredProfile1 is the first fixed hardware profile slot; slot n is FileStoredProfile1+n.
	FileStoredProfile1 FileID = 0x0007
	// FileListing lists the files in device storage.
	FileListing FileID = 0x0011
)

const (
	// fileHandle is the buffer handle used for file transfers.
	fileHandle byte = 0x01
	// maxFileSize bounds reads; device files are at most a few hundred bytes.
	maxFileSize = 4096
	// requestCapacity is the number of argument bytes a request report carries.
	requestCapacity = reportSize - 3
)

func (f FileID) String() string {
	return fmt.Sprintf("%#04x", uint16(f))
}

// ReadFile returns the contents of a file in the target's storage.
func (c *Client) ReadFile(t Target, id FileID) ([]byte, error) {
	var data []byte
	err := c.withFile(t, id, func() error {
		info, err := c.request(t, cmdDescribeBuffer, []byte{fileHandle})
		if err != nil {
			return err
		}
		if len(info) < 6 {
			return fmt.Errorf("bragi: short size reply for file %s", id)
		}
		size := binary.LittleEndian.Uint32(info[2:6])
		if size > maxFileSize {
			return fmt.Errorf("bragi: file %s reports size %d", id, size)
		}
		data = make([]byte, 0, size)
		for len(data) < int(size) {
			chunk, err := c.request(t, cmdReadBuffer, []byte{fileHandle})
			if err != nil {
				return err
			}
			data = append(data, chunk[:min(int(size)-len(data), len(chunk))]...)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading file %s: %w", id, err)
	}
	return data, nil
}

// WriteFile replaces the contents of a file in the target's storage.
func (c *Client) WriteFile(t Target, id FileID, data []byte) error {
	err := c.withFile(t, id, func() error {
		args := binary.LittleEndian.AppendUint32([]byte{fileHandle}, uint32(len(data)))
		n := min(len(data), requestCapacity-len(args))
		if _, err := c.request(t, cmdWriteBufferBegin, append(args, data[:n]...)); err != nil {
			return err
		}
		for n < len(data) {
			m := min(len(data)-n, requestCapacity-1)
			if _, err := c.request(t, cmdWriteBuffer, append([]byte{fileHandle}, data[n:n+m]...)); err != nil {
				return err
			}
			n += m
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("writing file %s: %w", id, err)
	}
	return nil
}

// withFile opens a file on the transfer handle, runs fn and closes the handle.
func (c *Client) withFile(t Target, id FileID, fn func() error) error {
	open := func() error {
		_, err := c.request(t, cmdOpenFile, binary.LittleEndian.AppendUint16([]byte{fileHandle}, uint16(id)))
		return err
	}
	err := open()
	if errors.Is(err, StatusInvalidState) { // handle left open by an earlier session
		if err = c.closeHandle(t); err == nil {
			err = open()
		}
	}
	if err != nil {
		return err
	}
	return errors.Join(fn(), c.closeHandle(t))
}

func (c *Client) closeHandle(t Target) error {
	_, err := c.request(t, cmdCloseHandle, []byte{0x01, fileHandle})
	return err
}
