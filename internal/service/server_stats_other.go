//go:build !linux

package service

func readSystemStats(string) (SystemStats, bool) { return SystemStats{}, false }

func readProcessorSample() (processorSample, bool) { return processorSample{}, false }
