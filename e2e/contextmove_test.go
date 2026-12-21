package e2e

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/reasonr-lang/reasonr-engine/kind/kindtest"
	reasonrd "github.com/reasonr-lang/reasonr-engine/server"
)

// TestContextMove: the taxi's Dispatch moved from the main PostgreSQL
// database to one of its own (reasonrd context move, compiler plan 0050,
// C5) by another process while the engine serves it under load: no action
// fails — the moments it is held are answered 503, which the apps repeat —
// its records and the trips the orders open are in its database, and the
// rows it left are dropped.
func TestContextMove(t *testing.T) {
	dsn := os.Getenv("REASONR_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("REASONR_TEST_POSTGRES is not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano() % 1e12
	schemas := []string{fmt.Sprintf("mv_main_%d", stamp), fmt.Sprintf("mv_dsp_%d", stamp)}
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
	cfg := filepath.Join(t.TempDir(), "engine.yaml")
	if err := os.WriteFile(cfg, []byte(fmt.Sprintf(`
stores:
  main: { type: postgres, dsn: %q }
  dispatch: { type: postgres, dsn: %q }
state: main
events: main
context_stores: [dispatch]
ingress:
  - { type: http, listen: "127.0.0.1:0" }
crypto:
  kms: { type: local, key: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" }
telemetry:
  logs: { level: warn }
`, dsn+sep+"search_path="+schemas[0], dsn+sep+"search_path="+schemas[1])), 0o644); err != nil {
		t.Fatal(err)
	}
	model := kindtest.ModelDir("taxi")
	t.Setenv("REASONR_MODULES", kindtest.Modules())
	var log kindtest.Buffer
	if code := reasonrd.Run(ctx, []string{"migrate", "--config", cfg, "--model", model}, os.Stdout, &log); code != 0 {
		t.Fatalf("migrate: %d\n%s", code, log.String())
	}
	base, stop := server(t, "--config", cfg, "--model", model, "--test")
	defer stop()

	// The load: drivers registered in Dispatch, orders in Ordering whose
	// trips open in Dispatch, each repeated on 503 as the apps repeat.
	post := func(path, who, body string) error {
		for {
			req, _ := http.NewRequest("POST", base+path, strings.NewReader(body))
			req.Header.Set("Authorization", who)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			raw, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			switch {
			case resp.StatusCode == 200:
				return nil
			case resp.StatusCode == http.StatusServiceUnavailable:
				time.Sleep(50 * time.Millisecond)
			default:
				return fmt.Errorf("%s: %d %s", path, resp.StatusCode, raw)
			}
		}
	}
	id := func(kind string, n int) string { return fmt.Sprintf("00000000-0000-4000-8%s-%012d", kind, n) }
	register := func(n int) error {
		return post("/api/Driver/"+id("0d1", n)+"/Register", "Test role=admin",
			fmt.Sprintf(`{"driverName":"Driver %d","driverCar":{"plate":"P%07d","model":"Kia Rio","carClass":"economy"}}`, n, n))
	}
	order := func(n int) error {
		c := id("0c1", n)
		cust := "Test actor=Customer:" + c
		if err := post("/api/Customer/"+c+"/SignUp", cust, fmt.Sprintf(`{"phoneNumber":"+7999%07d"}`, n)); err != nil {
			return err
		}
		return post("/api/Customer/"+c+"/OrderTaxi", cust, `{"orderId":"`+id("0a1", n)+`","orderRoute":{"from":{"lat":55.75,"lon":37.62},"to":{"lat":55.75,"lon":37.62},"distanceKm":3},"requestedClass":"economy"}`)
	}
	for n := range 10 {
		if err := register(n); err != nil {
			t.Fatal(err)
		}
		if err := order(n); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	var done atomic.Bool
	var failed atomic.Int64
	var drivers, orders atomic.Int64
	drivers.Store(10)
	orders.Store(10)
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; !done.Load(); i++ {
				n := 1000 + w*100000 + i
				var err error
				if i%2 == 0 {
					if err = register(n); err == nil {
						drivers.Add(1)
					}
				} else if err = order(n); err == nil {
					orders.Add(1)
				}
				if err != nil {
					t.Logf("a failed action: %v", err)
					failed.Add(1)
				}
			}
		}()
	}
	time.Sleep(500 * time.Millisecond)
	var out kindtest.Buffer
	log = kindtest.Buffer{}
	if code := reasonrd.Run(ctx, []string{"context", "move", "--config", cfg, "--model", model, "--context", "Dispatch", "--main", "dispatch"}, &out, &log); code != 0 {
		t.Fatalf("context move: %d\n%s%s", code, out.String(), log.String())
	}
	t.Log(out.String())
	time.Sleep(2 * time.Second) // the server's fences are read again each second
	done.Store(true)
	wg.Wait()
	if failed.Load() > 0 {
		t.Errorf("%d actions failed under the move", failed.Load())
	}
	t.Logf("%d drivers, %d orders", drivers.Load(), orders.Load())

	count := func(schema, table string) int {
		var n int
		if err := conn.QueryRow(ctx, "select count(*) from "+schema+"."+table).Scan(&n); err != nil {
			t.Fatalf("%s.%s: %v", schema, table, err)
		}
		return n
	}
	if got := count(schemas[1], "e_dispatch__driver"); got != int(drivers.Load()) {
		t.Errorf("drivers in Dispatch's database: %d of %d", got, drivers.Load())
	}
	deadline := time.Now().Add(30 * time.Second)
	for count(schemas[1], "e_dispatch__trip") != int(orders.Load()) {
		if time.Now().After(deadline) {
			t.Fatalf("trips in Dispatch's database: %d of %d orders", count(schemas[1], "e_dispatch__trip"), orders.Load())
		}
		time.Sleep(200 * time.Millisecond)
	}
	if got := count(schemas[0], "e_ordering__order"); got != int(orders.Load()) {
		t.Errorf("orders in the main database: %d of %d", got, orders.Load())
	}
	// The rows it left dropped from the main database; it stays refused there.
	out, log = kindtest.Buffer{}, kindtest.Buffer{}
	if code := reasonrd.Run(ctx, []string{"context", "move", "--config", cfg, "--model", model, "--context", "Dispatch", "--drop-old", "main"}, &out, &log); code != 0 {
		t.Fatalf("--drop-old: %d\n%s%s", code, out.String(), log.String())
	}
	if got := count(schemas[0], "e_dispatch__driver"); got != 0 {
		t.Errorf("drivers left in the main database: %d", got)
	}
	if err := register(999999); err != nil {
		t.Errorf("a driver after the drop: %v", err)
	}
}
