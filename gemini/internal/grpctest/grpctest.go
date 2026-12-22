// Package grpctest serves a fake gRPC service in memory, for testing clients built on Google Cloud API connections
package grpctest

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// bufferSize is the in-memory listener's buffer
const bufferSize = 1 << 20

// dialer connects to an in-memory listener whatever address grpc asks for
type dialer struct {
	listener *bufconn.Listener
}

// dial opens a connection to the listener
func (d dialer) dial(ctx context.Context, _ string) (net.Conn, error) {
	return d.listener.DialContext(ctx)
}

// Conn serves impl as the service desc describes and returns a connection to it, both closed when the test ends
func Conn(t *testing.T, desc *grpc.ServiceDesc, impl any) *grpc.ClientConn {
	t.Helper()

	listener := bufconn.Listen(bufferSize)

	server := grpc.NewServer()
	server.RegisterService(desc, impl)

	go server.Serve(listener) //nolint:errcheck

	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet", grpc.WithContextDialer(dialer{listener: listener}.dial), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpctest: dial: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}
