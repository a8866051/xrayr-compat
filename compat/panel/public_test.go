package panel

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"github.com/XrayR-project/XrayR/api"
	"github.com/XrayR-project/XrayR/service/controller"
	u "github.com/refraction-networking/utls"
	xnet "github.com/xtls/xray-core/common/net"
	"github.com/xtls/xray-core/core"
	"sync"

	xtls "github.com/xtls/xray-core/transport/internet/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPublicTLS(t *testing.T) {
	if os.Getenv("TEST_PUBLIC_TLS") != "1" {
		t.Skip("opt-in live HTTPS test")
	}
	var speed uint64
	target := httptest.NewUnstartedServer(nil)
	target.EnableHTTP2 = true
	target.StartTLS()
	defer target.Close()
	body := strings.Repeat("vision", 65536)
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, body) }))
	defer site.Close()
	key, e := ecdh.X25519().GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	enc := base64.RawURLEncoding.EncodeToString
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	id := "d5ce44f4-3262-4819-92b4-daf6a34d77bf"
	p := localPanel{n: api.NodeInfo{NodeID: 1, NodeType: "V2ray", EnableVless: true, VlessFlow: "xtls-rprx-vision", TransportProtocol: "tcp", Port: uint32(port)}, users: []api.UserInfo{{UID: 1, Email: "test@example.org", UUID: id, DeviceLimit: 2, SpeedLimit: speed}}}
	s := new(Panel).loadCore(&Config{})
	defer s.Close()
	if e = s.Start(); e != nil {
		t.Fatal(e)
	}
	c := controller.New(s, p, &controller.Config{UpdatePeriodic: 3600, DisableGetRule: true, ListenIP: "127.0.0.1", EnableREALITY: true, REALITYConfigs: &controller.REALITYConfig{Dest: target.Listener.Addr().String(), ServerNames: []string{"example.com"}, ShortIds: []string{"abcd"}, PrivateKey: enc(key.Bytes())}}, "local")
	if e = c.Start(); e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	for _, fp := range []string{"hellochrome_120", "chrome"} {
		a, b := net.Pipe()
		probe := u.UClient(a, &u.Config{ServerName: "example.com"}, *xtls.GetFingerprint(fp))
		if err := probe.BuildHandshakeState(); err != nil {
			t.Fatal(err)
		}
		x, pq := false, false
		for _, k := range probe.HandshakeState.Hello.KeyShares {
			x = x || k.Group == u.X25519
			pq = pq || k.Group == u.X25519MLKEM768
		}
		a.Close()
		b.Close()
		if !x || pq != (fp == "chrome") {
			t.Fatal(fp, x, pq)
		}
		t.Log("fingerprint", fp, "X25519", x, "X25519MLKEM768", pq, "port", port)
		cfg := fmt.Sprintf(`{"outbounds":[{"protocol":"vless","settings":{"address":"127.0.0.1","port":%d,"id":"%s","encryption":"none","flow":"xtls-rprx-vision"},"streamSettings":{"network":"tcp","security":"reality","realitySettings":{"serverName":"example.com","fingerprint":"%s","shortId":"abcd","password":"%s"}}}]}`, port, id, fp, enc(key.PublicKey().Bytes()))
		client, e := core.StartInstance("json", []byte(cfg))
		if e != nil {
			t.Fatal(e)
		}
		defer client.Close()
		var wg sync.WaitGroup
		for _, domain := range []string{"play-fe.googleapis.com", "android.googleapis.com"} {
			wg.Add(1)
			go func(domain string) {
				defer wg.Done()
				for _, proxied := range []bool{false, true} {
					tr := &http.Transport{DisableKeepAlives: true, ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13}}
					if proxied {
						tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
							dest, err := xnet.ParseDestination("tcp:" + addr)
							if err != nil {
								return nil, err
							}
							return core.Dial(ctx, client, dest)
						}
					}
					h := http.Client{Transport: tr, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
					for i := 0; i < 3; i++ {
						resp, err := h.Get("https://" + domain + "/")
						if err != nil {
							t.Errorf("%s %s proxy=%t %v", fp, domain, proxied, err)
							break
						}
						n, err := io.Copy(io.Discard, resp.Body)
						resp.Body.Close()
						t.Log(fp, domain, proxied, resp.Proto, resp.StatusCode, n, err)
						if err != nil {
							t.Error(err)
						}
					}
				}
			}(domain)
		}
		wg.Wait()
	}
}
