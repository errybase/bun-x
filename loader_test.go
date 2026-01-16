package bunx_test

import (
	"context"
	"database/sql"
	"reflect"
	"sync"
	"testing"

	bunx "github.com/errybase/bun-x"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/driver/sqliteshim"
)

type User struct {
	ID   int64 `bun:",pk,autoincrement"`
	Name string
}

var users = []User{
	{
		ID:   1,
		Name: "admin",
	},
	{
		ID:   2,
		Name: "root",
	},
}

type Auth struct {
	UserID   int64  `bun:",pk"`
	Provider string `bun:",pk"`
	Secret   string
}

var auths = []Auth{
	{
		UserID:   1,
		Provider: "google",
		Secret:   "foo",
	},
	{
		UserID:   1,
		Provider: "facebook",
		Secret:   "bar",
	},
	{
		UserID:   2,
		Provider: "facebook",
		Secret:   "baz",
	},
}

var queries []string

type queryHook struct{}

func (h *queryHook) BeforeQuery(ctx context.Context, qe *bun.QueryEvent) context.Context {
	queries = append(queries, qe.Query)
	return ctx
}
func (h *queryHook) AfterQuery(ctx context.Context, qe *bun.QueryEvent) {}

// Open database connection
var sqldb, _ = sql.Open(sqliteshim.ShimName, "file::memory:?cache=shared")

// Create Bun database instance
var db = bun.NewDB(sqldb, sqlitedialect.New()).WithQueryHook(&queryHook{})

func setup(ctx context.Context) error {
	// Create tables
	if err := db.ResetModel(ctx, (*User)(nil), (*Auth)(nil)); err != nil {
		return err
	}

	// Seed data
	if _, err := db.NewInsert().Model(&users).Exec(ctx); err != nil {
		return err
	}
	if _, err := db.NewInsert().Model(&auths).Exec(ctx); err != nil {
		return err
	}

	return nil
}

func cleanup() {
	db.Close()
}

func TestModelLoader(t *testing.T) {
	if err := setup(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	md := bunx.NewModelLoader(db)

	t.Run("loads users", func(t *testing.T) {
		queries = []string{}

		var fns []func()
		for _, user := range users {
			thunk := md.Load(t.Context(), &User{ID: user.ID})
			fns = append(fns, func() {
				if data, err := thunk(); err != nil {
					t.Error(err)
				} else if u := data.(*User); *u != user {
					t.Errorf("want: %+v, got: %+v", &user, u)
				}
			})
		}

		var wg sync.WaitGroup
		for _, fn := range fns {
			wg.Go(fn)
		}
		wg.Wait()

		if want := []string{
			`SELECT "user"."id", "user"."name" FROM "users" AS "user" WHERE "user"."id" IN (1, 2)`,
		}; !reflect.DeepEqual(want, queries) {
			t.Errorf("want: %s, got: %s", want, queries)
		}
	})

	t.Run("loads users and auths", func(t *testing.T) {
		queries = []string{}
		var fns []func()
		for _, user := range users {
			thunk := md.Load(t.Context(), &User{ID: user.ID})
			fns = append(fns, func() {
				if data, err := thunk(); err != nil {
					t.Error(err)
				} else if u := data.(*User); *u != user {
					t.Errorf("want: %+v, got: %+v", &user, u)
				}
			})
		}
		for _, auth := range auths {
			thunk := md.Load(t.Context(), &Auth{UserID: auth.UserID, Provider: auth.Provider})
			fns = append(fns, func() {
				if data, err := thunk(); err != nil {
					t.Error(err)
				} else if v := data.(*Auth); *v != auth {
					t.Errorf("want: %+v, got: %+v", &auth, v)
				}
			})
		}

		var wg sync.WaitGroup
		for _, fn := range fns {
			wg.Go(fn)
		}
		wg.Wait()

		if want := []string{
			`SELECT "user"."id", "user"."name" FROM "users" AS "user" WHERE "user"."id" IN (1, 2)`,
			`SELECT "auth"."user_id", "auth"."provider", "auth"."secret" FROM "auths" AS "auth" WHERE ("auth"."user_id", "auth"."provider") IN ((1, 'google'), (1, 'facebook'), (2, 'facebook'))`,
		}; !reflect.DeepEqual(want, queries) {
			t.Errorf("want: %s, got: %s", want, queries)
		}
	})
}
