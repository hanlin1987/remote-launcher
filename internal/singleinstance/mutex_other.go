//go:build !windows

package singleinstance

func Acquire(name string) (func(), bool, error) {
	return func() {}, true, nil
}
