package internal

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"net"
	"time"
)

type Request struct {
	Buffer []byte
	Addr   net.Addr
}

func (r *Request) Decode(out interface{}) {
	reader := bytes.NewReader(r.Buffer)
	decoder := gob.NewDecoder(reader)
	if err := decoder.Decode(out); err != nil {
		panic(err)
	}
}

type Response struct {
	conn net.PacketConn
	addr net.Addr
}

func (r *Response) Send(data interface{}) {
	// Convert struct to buffer
	buff := encodeUDP(data)

	// Send
	_, err := r.conn.WriteTo(buff, r.addr)
	if err != nil {
		panic(err)
	}
}

type Handler func(req Request, res Response)

func ListenUDP(cfg *Config, handle Handler) {
	// Listen to UDP
	conn, err := net.ListenPacket("udp", cfg.Bind)
	if err != nil {
		panic(fmt.Errorf("error listening on %s: %v", cfg.Bind, err))
	}
	defer conn.Close()

	// Accepts any request
	buffer := make([]byte, 1024)

	for {
		n, addr, err := conn.ReadFrom(buffer)
		if err != nil {
			continue
		}

		handle(Request{buffer[:n], addr}, Response{conn, addr})
	}
}

func ReqUDP(addr string, data interface{}, response interface{}) {
	// Connection UDP
	conn, err := net.Dial("udp", addr)
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	// Send request
	_, _ = conn.Write(encodeUDP(data))

	// Get response
	respBuffer := make([]byte, 1024)
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	n, err := conn.Read(respBuffer)
	if err != nil {
		panic(err)
	}

	// Decode
	reader := bytes.NewReader(respBuffer[:n])
	decoder := gob.NewDecoder(reader)
	if err := decoder.Decode(response); err != nil {
		panic(err)
	}
}

func encodeUDP(data interface{}) []byte {
	var buffer bytes.Buffer
	encoder := gob.NewEncoder(&buffer)
	if err := encoder.Encode(data); err != nil {
		panic(err)
	}

	return buffer.Bytes()
}
