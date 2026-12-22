package panel

import (
	"bytes"
	"context"
	"crypto/tls"
	u "github.com/refraction-networking/utls"
	r "github.com/xtls/reality"
	"github.com/xtls/xray-core/common/buf"
	. "github.com/xtls/xray-core/proxy"
	"github.com/xtls/xray-core/transport/internet/reality"
	xtls "github.com/xtls/xray-core/transport/internet/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type closeRecorder struct {
	net.Conn
	n int
}

func (r *closeRecorder) Write(p []byte) (int, error) { r.n += len(p); return r.Conn.Write(p) }

type visionSink struct{}

func (visionSink) WriteMultiBuffer(b buf.MultiBuffer) error { buf.ReleaseMulti(b); return nil }

type visionSource struct{ b *buf.Buffer }

func (s visionSource) ReadMultiBuffer() (buf.MultiBuffer, error) { return buf.MultiBuffer{s.b}, nil }

func TestVisionClose(t *testing.T) {
	type suppressor interface {
		net.Conn
		SuppressCloseNotify()
	}
	var _ = []suppressor{&xtls.Conn{}, &xtls.UConn{}, &reality.Conn{}, &reality.UConn{}}
	srv := httptest.NewTLSServer(nil)
	defer srv.Close()
	for _, kind := range []string{"tls", "reality", "utls", "reality-utls"} {
		for _, mode := range []string{"normal", "read", "write", "final-direct", "final-uplink"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				raw, err := net.Dial("tcp", srv.Listener.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				defer raw.Close()
				rec := &closeRecorder{Conn: raw}
				roots := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
				var c interface {
					net.Conn
					Handshake() error
				}
				switch kind {
				case "tls":
					c = &xtls.Conn{Conn: tls.Client(rec, &tls.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS13})}
				case "reality":
					c = &reality.Conn{Conn: r.Client(rec, &r.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS13})}
				default:
					uc := u.UClient(rec, &u.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS13}, u.HelloGolang)
					if kind == "utls" {
						c = &xtls.UConn{UConn: uc}
					} else {
						c = &reality.UConn{UConn: uc}
					}
				}
				if err := c.Handshake(); err != nil {
					t.Fatal(err)
				}
				id := make([]byte, 16)
				s := NewTrafficState(id)

				s.NumberOfPacketToFilter = 0
				ctx := context.Background()
				b := buf.New()
				b.Write([]byte{23, 3, 3, 0, 1, 0})
				if mode == "final-direct" || mode == "final-uplink" {
					s.IsTLS = true
					s.EnableXtls = true
					uplink := mode == "final-uplink"
					w := NewVisionWriter(buf.NewWriter(c), s, uplink, ctx, c, nil, nil)
					if err := w.WriteMultiBuffer(buf.MultiBuffer{b}); err != nil {
						t.Fatal(err)
					}
					if !(s.Inbound.DownlinkWriterDirectCopy || s.Outbound.UplinkWriterDirectCopy) {
						t.Fatal("Direct not signaled")
					}
				} else if mode == "read" {
					mb, err := NewVisionReader(visionSource{XtlsPadding(b, CommandPaddingDirect, &id, true, ctx, []uint32{900, 500, 900, 256})}, s, true, ctx, c, new(bytes.Reader), new(bytes.Buffer), nil).ReadMultiBuffer()
					buf.ReleaseMulti(mb)
					if err != nil || !s.Inbound.UplinkReaderDirectCopy {
						t.Fatal("no read switch", err)
					}
				} else {
					b.Release()
					s.Inbound.IsPadding = false
					s.Inbound.DownlinkWriterDirectCopy = mode == "write"
					w := NewVisionWriter(visionSink{}, s, false, ctx, c, nil, nil)
					if err := w.WriteMultiBuffer(nil); err != nil {
						t.Fatal(err)
					}
				}
				rec.n = 0
				if err := c.Close(); err != nil {
					t.Fatal(err)
				}
				t.Log("bytes written on close", rec.n)
				if (rec.n > 0) != (mode == "normal") {
					t.Fatal("unexpected close record")
				}
			})
		}
	}
}
