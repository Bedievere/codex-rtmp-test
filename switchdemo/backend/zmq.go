package main

import (
	"time"

	zmq "github.com/pebbe/zmq4"
)

type zmqReqSocket struct {
	sock *zmq.Socket
}

type zmqFlags = zmq.Flag

func newZmqReqSocket(addr string) (*zmqReqSocket, error) {
	sock, err := zmq.NewSocket(zmq.REQ)
	if err != nil {
		return nil, err
	}
	_ = sock.SetRcvtimeo(2 * time.Second)
	_ = sock.SetSndtimeo(2 * time.Second)
	_ = sock.SetLinger(0)
	if err := sock.Connect(addr); err != nil {
		_ = sock.Close()
		return nil, err
	}
	return &zmqReqSocket{sock: sock}, nil
}

func (z *zmqReqSocket) Send(msg string, flags zmqFlags) (int, error) {
	return z.sock.Send(msg, flags)
}

func (z *zmqReqSocket) Recv(flags zmqFlags) (string, error) {
	return z.sock.Recv(flags)
}

func (z *zmqReqSocket) Close() error {
	return z.sock.Close()
}
