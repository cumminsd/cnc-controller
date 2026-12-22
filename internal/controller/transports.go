package controller

import (
	"fmt"
	"net"
	"time"

	"go.bug.st/serial"
)

// OpenSerial opens a pure-Go USB serial connection to GRBL/grblHAL.
func OpenSerial(portName string, baudRate int) (Transport, error) {
	if portName == "" {
		return nil, fmt.Errorf("serial port name is required")
	}
	if baudRate <= 0 {
		return nil, fmt.Errorf("baud rate must be positive, got %d", baudRate)
	}
	port, err := serial.Open(portName, &serial.Mode{
		BaudRate: baudRate,
		DataBits: 8,
		Parity:   serial.NoParity,
		StopBits: serial.OneStopBit,
	})
	if err != nil {
		return nil, fmt.Errorf("open serial port %s: %w", portName, err)
	}
	return port, nil
}

// ListSerialPorts returns available serial port names on the host.
func ListSerialPorts() ([]string, error) {
	return serial.GetPortsList()
}

// OpenTCP opens a network Telnet/TCP connection to a grblHAL controller.
func OpenTCP(addr string, timeout time.Duration) (Transport, error) {
	if addr == "" {
		return nil, fmt.Errorf("TCP address is required")
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, fmt.Errorf("connect TCP %s: %w", addr, err)
	}
	return conn, nil
}
