//go:build !wasm

package wllama

import "webtyp.com/context"

func defaultBackend() runtimeBackend {
	return stubBackend{}
}

type stubBackend struct{}

func (stubBackend) load(*context.Context, Config) error                { return ErrBrowserOnly }
func (stubBackend) systemOne(*context.Context, string) (string, error) { return "", ErrBrowserOnly }
func (stubBackend) chatCompletion(*context.Context, string) (string, error) {
	return "", ErrBrowserOnly
}
func (stubBackend) usesWebGPU() bool { return false }
func (stubBackend) close() error     { return nil }
