package e2e

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/reasonr-lang/reasonr-engine/kind/kindtest"
)

// TestGateway: a gateway process (--roles gateway, compiler plan 0049, T4)
// serves the queries and the live queries itself and forwards the
// commands to the api role; a live query on the gateway sees a change the
// api role committed, through the hub.
func TestGateway(t *testing.T) {
	cfg, _ := pgSetup(t, "  default: {}")
	model := kindtest.ModelDir("taxi")
	api, stopAPI := server(t, "--config", cfg, "--model", model, "--test", "--roles", "api,timers")
	defer stopAPI()
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	gcfg := filepath.Join(t.TempDir(), "gateway.yaml")
	if err := os.WriteFile(gcfg, append(data, []byte("gateway: { api: \""+api+"\" }\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	gw, stopGW := server(t, "--config", gcfg, "--model", model, "--test", "--roles", "gateway")
	defer stopGW()
	const (
		c1 = "00000000-0000-4000-8000-0000000000c1"
		d1 = "00000000-0000-4000-8000-0000000000d1"
	)
	cust, admin := "Test actor=Customer:"+c1, "Test role=admin"
	must := func(code int, body string) string {
		t.Helper()
		if code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		return body
	}
	// A command through the gateway is the api role's.
	must(call(t, gw, "POST", "/api/Customer/"+c1+"/SignUp", cust, `{"phoneNumber":"+79990000000"}`))
	if body := must(call(t, api, "GET", "/api/Customer/Profile", cust, ``)); !strings.Contains(body, "+79990000000") {
		t.Fatalf("the command did not reach the api role: %s", body)
	}
	// A live query on the gateway, a change on the api role.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", gw+"/api/Driver/FreeDrivers?wantedClass=economy", nil)
	req.Header.Set("Authorization", "Test role=dispatcher")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("a live query on the gateway: %v %v", err, resp)
	}
	defer resp.Body.Close()
	results := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				results <- d
			}
		}
	}()
	first := <-results
	must(call(t, api, "POST", "/api/Driver/"+d1+"/Register", admin,
		`{"driverName":"John","driverCar":{"plate":"A001AA77","model":"Kia Rio","carClass":"economy"}}`))
	must(call(t, api, "POST", "/api/Driver/"+d1+"/GoOnline", "Test actor=Driver:"+d1, ``))
	select {
	case d := <-results:
		if d == first || !strings.Contains(d, "John") {
			t.Fatalf("the live query after the change: %q (first %q)", d, first)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the gateway's live query did not see the api role's change")
	}
}
