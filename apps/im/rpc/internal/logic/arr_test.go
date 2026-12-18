package logic

import (
	"fmt"
	"sync"
	"testing"
)

// ParallelSquares 并发计算切片各分片的平方和，返回切片数组
// nums: 输入切片
// n: 启动的 goroutine 数量
func ParallelSquares(nums []int, n int) []int64 {
	totalLen := len(nums)

	// 预先分配长度为 n 的切片，用于存放每个 goroutine 的计算结果
	results := make([]int64, n)
	var wg sync.WaitGroup

	// 均分任务并启动 n 个 goroutine
	for i := 0; i < n; i++ {
		start := i * totalLen / n
		end := (i + 1) * totalLen / n

		wg.Add(1)
		// 传入协程索引 idx，保证结果按顺序放入 results[idx]
		go func(idx int, subSlice []int) {
			defer wg.Done()
			var localSum int64
			for _, v := range subSlice {
				localSum += int64(v) * int64(v)
			}
			// 按索引写入，保证顺序绝对与原切片一致
			results[idx] = localSum
		}(i, nums[start:end])
	}

	// 等待所有协程执行完毕
	wg.Wait()

	return results
}

func TestNew2(t *testing.T) {
	nums := []int{6, 7, 8}
	goroutineNum := 3

	// 得到结果数组
	results := ParallelSquares(nums, goroutineNum)

	fmt.Printf("原切片: %v\n", nums)
	fmt.Printf("各协程计算得到的平方数组: %v\n", results)
}
