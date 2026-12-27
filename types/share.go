package types

import (
	"net"
)

type Share struct {
	Mode       string    `json:"mode,omitempty"`
	JobId      string    `json:"jobId"`
	RemoteAddr net.Addr  `json:"remoteAddr"`
	Miner      string    `json:"miner"`
	Rig        string    `json:"rig"`
	ErrorCode  ErrorWrap `json:"errorCode"`
	Diff       float64   `json:"shareDiff"`
}
