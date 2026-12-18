//go:build race

package engine

// raceDetectorEnabled 在 go test -race 下为 true，性能阈值测试需跳过（race 插桩会放大耗时与内存）。
const raceDetectorEnabled = true
