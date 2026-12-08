package clean

import "fmt"

func ExampleBatches() {
	fmt.Println(len(Batches([]string{"a"})))
	// Output:
	// 1
}
