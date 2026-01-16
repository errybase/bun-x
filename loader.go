package bunx

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/graph-gophers/dataloader/v7"
	"github.com/uptrace/bun"
)

func NewModelLoader(db bun.IDB) *dataloader.Loader[any, any] {
	return dataloader.NewBatchedLoader(func(ctx context.Context, models []any) (results []*dataloader.Result[any]) {
		ids, modelMap := []string{}, map[reflect.Type][]any{}
		for _, mod := range models {
			ids = append(ids, identify(db, mod))
			t := reflect.TypeOf(mod).Elem()
			modelMap[t] = append(modelMap[t], mod)
		}

		dataMap, errMap := map[string]any{}, map[string]error{}
		for _, mods := range modelMap {
			err := db.NewSelect().Model(&mods).WherePK().Scan(ctx)
			for _, mod := range mods {
				id := identify(db, mod)
				dataMap[id] = mod
				errMap[id] = err
			}
		}

		for _, id := range ids {
			results = append(results, &dataloader.Result[any]{
				Data:  dataMap[id],
				Error: errMap[id],
			})
		}
		return
	})
}

func identify(db bun.IDB, model any) (id string) {
	var pks []string
	t, v := reflect.TypeOf(model).Elem(), reflect.ValueOf(model).Elem()
	for _, pk := range db.Dialect().Tables().Get(t).PKs {
		pks = append(pks, fmt.Sprint(v.FieldByName(pk.GoName).Interface()))
	}
	id = fmt.Sprintf("%s:%s", t.Name(), strings.Join(pks, "_"))
	return
}
