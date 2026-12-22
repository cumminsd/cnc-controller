package controller

import "io"

// Transport abstracts a serial or network connection to GRBL/grblHAL.
type Transport interface {
	io.ReadWriteCloser
}
