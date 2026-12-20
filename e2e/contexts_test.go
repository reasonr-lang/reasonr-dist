package e2e

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tycheg/reasonr-engine/kind/kindtest"
	reasonrd "github.com/tycheg/reasonr-engine/server"
)

// TestContextsApart: two processes of the taxi, each with a database of
// its own — Ordering and Auth in one, Dispatch in the other — and nothing
// shared but the bus (compiler plan 0050, C2): an order opens a trip in the
// other process through its events on Kafka, and the trip's offer reaches
// the order back the same way.
func TestContextsApart(t *testing.T) {
	dsn := os.Getenv("REASONR_TEST_POSTGRES")
	addr := os.Getenv("REASONR_TEST_KAFKA")
	if dsn == "" || addr == "" {
		t.Skip("REASONR_TEST_POSTGRES or REASONR_TEST_KAFKA is not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano() % 1e12
	schemas := []string{fmt.Sprintf("ord_%d", stamp), fmt.Sprintf("dsp_%d", stamp)}
	for _, s := range schemas {
		if _, err := conn.Exec(ctx, "create schema "+s); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, s := range schemas {
			_, _ = conn.Exec(context.Background(), "drop schema "+s+" cascade")
		}
		_ = conn.Close(context.Background())
	})
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	prefix := fmt.Sprintf("apart-%d", stamp)
	config := func(schema, contexts string) string {
		cfg := filepath.Join(t.TempDir(), "engine.yaml")
		if err := os.WriteFile(cfg, []byte(fmt.Sprintf(`
stores:
  main: { type: postgres, dsn: %q }
state: main
events: main
bus: { type: kafka, brokers: [%s], topic: "%s.{kind}.{type}", create_topics: { partitions: 1 } }
contexts: %s
ingress:
  - { type: http, listen: "127.0.0.1:0" }
crypto:
  kms: { type: local, key: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" }
telemetry:
  logs: { level: warn }
`, dsn+sep+"search_path="+schema, addr, prefix, contexts)), 0o644); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	model := kindtest.ModelDir("taxi")
	t.Setenv("REASONR_MODULES", kindtest.Modules())
	ordering := config(schemas[0], "{ Dispatch: { serve: false, bus: true } }")
	dispatch := config(schemas[1], "{ Ordering: { serve: false, bus: true }, Auth: { serve: false, bus: true } }")
	for _, cfg := range []string{ordering, dispatch} {
		var log kindtest.Buffer
		if code := reasonrd.Run(ctx, []string{"migrate", "--config", cfg, "--model", model}, os.Stdout, &log); code != 0 {
			t.Fatalf("migrate: %d\n%s", code, log.String())
		}
	}
	a, stopA := server(t, "--config", ordering, "--model", model, "--test")
	defer stopA()
	b, stopB := server(t, "--config", dispatch, "--model", model, "--test")
	defer stopB()
	const (
		c1 = "00000000-0000-4000-8000-0000000000c1"
		d1 = "00000000-0000-4000-8000-0000000000d1"
		o1 = "00000000-0000-4000-8000-0000000000a1"
	)
	cust, drv := "Test actor=Customer:"+c1, "Test actor=Driver:"+d1
	car := `{"plate":"A001AA77","model":"Kia Rio","carClass":"economy"}`
	for _, step := range []struct{ base, path, who, body string }{
		{b, "/api/Driver/" + d1 + "/Register", "Test role=admin", `{"driverName":"John","driverCar":` + car + `}`},
		{b, "/api/Driver/" + d1 + "/GoOnline", drv, ``},
		{a, "/api/Customer/" + c1 + "/SignUp", cust, `{"phoneNumber":"+79990000000"}`},
		{a, "/api/Customer/" + c1 + "/OrderTaxi", cust, `{"orderId":"` + o1 + `","orderRoute":{"from":{"lat":55.75,"lon":37.62},"to":{"lat":55.75,"lon":37.62},"distanceKm":3},"requestedClass":"economy"}`},
	} {
		if code, body := call(t, step.base, "POST", step.path, step.who, step.body); code != 200 {
			t.Fatalf("%s: %d %s", step.path, code, body)
		}
	}
	// The trip opens in the Dispatch process from the order's event on the
	// bus; the matching answer there reaches the order back.
	deadline := time.Now().Add(30 * time.Second)
	for {
		if code, body := call(t, b, "POST", "/api/Trip/"+o1+"/DriverFound", "Test role=matching", `{"driverId":"`+d1+`"}`); code != 200 {
			t.Fatalf("DriverFound: %d %s", code, body)
		}
		_, state := call(t, b, "GET", "/api/Driver/MyState", drv, "")
		_, card := call(t, a, "GET", "/api/Order/Card?orderId="+o1, cust, "")
		if strings.Contains(state, `"status":"offered"`) && strings.Contains(card, `"status":"offered"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the offer did not cross the bus: driver %s, order %s", state, card)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
