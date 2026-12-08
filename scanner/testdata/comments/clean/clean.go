//go:build go1.21

/*
 * Copyright 2026 Example Authors
 * SPDX-License-Identifier: Apache-2.0
 */

package clean

// Why: the payment provider refuses more than 100 items in one request.
const MaxItems = 100

func Batches(items []string) [][]string {
	var out [][]string
	for len(items) > MaxItems {
		out = append(out, items[:MaxItems])
		items = items[MaxItems:]
	}
	//nolint:makezero // the last batch keeps its own slice
	return append(out, items)
}

// Deprecated: use Batches.
func Split(items []string) [][]string {
	return Batches(items)
}
