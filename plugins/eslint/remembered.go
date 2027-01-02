package main

import (
	"strings"
	"sync"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// remembered is f, worked out once a key. A plan of a config read asks the same things of the same text over and over,
// gragas interprets the module and a call has a limit of time. A module is one call and then gone, so nothing is let go.
// f must give the same for the same key, and no caller may change what it gave.
func remembered[T any](f func(string) T) func(string) T {
	var held sync.Map
	return func(key string) T {
		if v, ok := held.Load(key); ok {
			return v.(T)
		}
		v, _ := held.LoadOrStore(key, f(key))
		return v.(T)
	}
}

// perConfig is remembered for what a function gives of a config list: its of works f out once a list.
type perConfig[T any] struct {
	held sync.Map
	f    func([]wire.Config) T
}

func (p *perConfig[T]) of(config []wire.Config) T {
	key := configKey(config)
	if v, ok := p.held.Load(key); ok {
		return v.(T)
	}
	v, _ := p.held.LoadOrStore(key, p.f(config))
	return v.(T)
}

// configKey is a config list as one text: each path and its data, with a sign no path holds between them.
func configKey(config []wire.Config) string {
	var b strings.Builder
	for _, f := range config {
		b.WriteString(f.Path)
		if f.Data != nil {
			b.WriteByte(1)
			b.Write(f.Data.Raw())
		}
		b.WriteByte(0)
	}
	return b.String()
}
