package server

import (
	_ "embed"
	"encoding/json"
	"sort"

	"github.com/reeper316099/worldloom/internal/shared"
)

//go:embed data/packs.json
var packsJSON []byte

//go:embed data/default-types.json
var defaultTypesJSON []byte

// BuiltinPacks are the shipped type packs (same data as packages/server/src/packs.ts).
var BuiltinPacks = func() map[string]shared.TypePack {
	var m map[string]shared.TypePack
	if err := json.Unmarshal(packsJSON, &m); err != nil {
		panic(err)
	}
	for k, p := range m {
		p.Normalize()
		m[k] = p
	}
	return m
}()

// BuiltinPackIDs in a stable order.
func BuiltinPackIDs() []string {
	ids := make([]string, 0, len(BuiltinPacks))
	for id := range BuiltinPacks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// DefaultEntityTypes are used for worlds created without a pack.
func DefaultEntityTypes() []shared.EntityType {
	var t []shared.EntityType
	if err := json.Unmarshal(defaultTypesJSON, &t); err != nil {
		panic(err)
	}
	for i := range t {
		t[i].Normalize()
	}
	return t
}
