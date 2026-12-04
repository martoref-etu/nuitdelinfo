package controller

import (
	"net/http"
	"runtime"

	"goyave.dev/goyave/v5"
)

const challengeBudgetMB = 300

type memoryMetrics struct {
	AllocBytes          uint64 `json:"allocBytes"`
	HeapInuseBytes      uint64 `json:"heapInuseBytes"`
	SysBytes            uint64 `json:"sysBytes"`
	HeapObjects         uint64 `json:"heapObjects"`
	NumGC               uint32 `json:"numGC"`
	Goroutines          int    `json:"goroutines"`
	MemLimitBytes       int64  `json:"memLimitBytes"`
	BudgetMB            int    `json:"budgetMB"`
	PrecompressedAssets bool   `json:"precompressedAssets"`
}

type Metrics struct {
	goyave.Component
	MemLimit      int64
	Precompressed bool
}

func (c *Metrics) RegisterRoutes(router *goyave.Router) {
	router.Get("/metrics/memory", c.Memory)
}

func (c *Metrics) Memory(response *goyave.Response, _ *goyave.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	response.Header().Set("Cache-Control", "no-store")
	response.JSON(http.StatusOK, memoryMetrics{
		AllocBytes:          m.Alloc,
		HeapInuseBytes:      m.HeapInuse,
		SysBytes:            m.Sys,
		HeapObjects:         m.HeapObjects,
		NumGC:               m.NumGC,
		Goroutines:          runtime.NumGoroutine(),
		MemLimitBytes:       c.MemLimit,
		BudgetMB:            challengeBudgetMB,
		PrecompressedAssets: c.Precompressed,
	})
}
