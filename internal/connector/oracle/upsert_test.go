package oracle

import (
	"context"
	"reflect"
	"testing"
)

func TestBuildUpsert(t *testing.T) {
	c := newTestConnector()
	stmt, args, err := c.BuildUpsert(context.Background(), "users", map[string]interface{}{"id": 7, "name": "Alice"}, []string{"id"})
	if err != nil {
		t.Fatal(err)
	}
	want := `MERGE INTO "TESTUSER"."users" t USING (SELECT :1 AS "id", :2 AS "name" FROM DUAL) s ON (t."id" = s."id") WHEN MATCHED THEN UPDATE SET t."name" = s."name" WHEN NOT MATCHED THEN INSERT ("id", "name") VALUES (s."id", s."name")`
	if stmt != want || !reflect.DeepEqual(args, []interface{}{7, "Alice"}) {
		t.Fatalf("unexpected statement or arguments: %s %v", stmt, args)
	}
}

func TestBuildUpsertCompositeKeyOnly(t *testing.T) {
	c := newTestConnector()
	stmt, _, err := c.BuildUpsert(context.Background(), "items", map[string]interface{}{"a": 1, "b": 2}, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	want := `MERGE INTO "TESTUSER"."items" t USING (SELECT :1 AS "a", :2 AS "b" FROM DUAL) s ON (t."a" = s."a" AND t."b" = s."b") WHEN NOT MATCHED THEN INSERT ("a", "b") VALUES (s."a", s."b")`
	if stmt != want {
		t.Fatalf("unexpected statement: %s", stmt)
	}
}

func TestBuildUpsertInvalidKeys(t *testing.T) {
	c := newTestConnector()
	for _, keys := range [][]string{nil, {"missing"}, {"id", "id"}, {""}} {
		if _, _, err := c.BuildUpsert(context.Background(), "users", map[string]interface{}{"id": 1}, keys); err == nil {
			t.Errorf("expected error for keys %v", keys)
		}
	}
}
