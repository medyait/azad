// Azad — MedyaIT · designed by Saeed

//go:build !linux

package xray

import "errors"

func cutSockets(ports []int, sources []string) (int, error) {
	if len(ports) == 0 || len(sources) == 0 {
		return 0, nil
	}
	return 0, errors.New("closing open connections needs Linux")
}
