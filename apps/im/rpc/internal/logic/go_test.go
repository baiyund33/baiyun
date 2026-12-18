package logic

import (
	"fmt"
	"sync"
	"testing"
)

// ParallelSumOfSquares 并发计算切片的平方和
func ParallelSumOfSquares(nums []int, n int) int64 {
	totalLen := len(nums)
	var wg sync.WaitGroup
	resultChan := make(chan int64, n)

	// 均分任务并启动 n 个 goroutine
	for i := 0; i < n; i++ {
		start := i * totalLen / n
		end := (i + 1) * totalLen / n

		wg.Add(1)
		go func(subSlice []int) {
			defer wg.Done()
			var localSum int64
			for _, v := range subSlice {
				localSum += int64(v) * int64(v)
			}
			resultChan <- localSum
		}(nums[start:end])
	}

	// 等待所有 goroutine 完成后关闭 channel
	wg.Wait()
	close(resultChan)

	// 【核心修复】：循环遍历 channel，把所有分片结果累加起来！
	var totalSum int64
	for partial := range resultChan {
		totalSum += partial
	}

	return totalSum
}

func TestNew(t *testing.T) {
	nums := []int{6, 7, 8}
	goroutineNum := 3

	// 直接返回总和 int64
	result := ParallelSumOfSquares(nums, goroutineNum)
	fmt.Printf("切片: %v\n", nums)
	// 这里直接打印 result，不用 <-
	fmt.Printf("使用 %d 个 goroutine 计算平方和结果: %d\n", goroutineNum, result)

	// 验证：6^2 + 7^2 + 8^2 = 36 + 49 + 64 = 149
	var verify int64
	for _, v := range nums {
		verify += int64(v * v)
	}
	fmt.Printf("单线程验证结果: %d\n", verify)
}
