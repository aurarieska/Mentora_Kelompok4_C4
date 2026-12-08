//go:build integration

package integration

import "testing"

func TestHealth_Integration(t *testing.T) {
	t.Run("both healthy", func(t *testing.T) {
		f := newFixture(t)
		r := f.send("GET", "/health", "", nil, "")
		r.expect(t, 200, "")
		data := dataOf[map[string]string](t, r)
		if data["db"] != "ok" || data["redis"] != "ok" {
			t.Fatalf("health data = %v", data)
		}
	})
	t.Run("PostgreSQL unavailable", func(t *testing.T) {
		f := newFixture(t)
		f.db.Close()
		f.send("GET", "/health", "", nil, "").expect(t, 503, "DB_DOWN")
	})
	t.Run("Redis unavailable", func(t *testing.T) {
		f := newFixture(t)
		if err := f.redis.Close(); err != nil {
			t.Fatal(err)
		}
		f.send("GET", "/health", "", nil, "").expect(t, 503, "REDIS_DOWN")
	})
}
