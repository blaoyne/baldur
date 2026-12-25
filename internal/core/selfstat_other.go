//go:build !linux

package core

// SelfStat – tylko w wersji na serwerze (Linux); okno na Windows go nie pokazuje.
type SelfStat struct{}

func selfStat() *SelfStat { return nil }
