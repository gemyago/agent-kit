# Test formats

These examples test a Two Sum function that returns the two distinct indices
whose values sum to the target. Exactly one pair exists. Either index order is
valid. Adapt the cases and names to each new problem.

## Go

Starter in `solution.go`:

```go
package solution

func TwoSum(nums []int, target int) []int {
    return nil
}
```

Tests in `solution_test.go`:

```go
package solution

import (
    "testing"

    "github.com/stretchr/testify/require"
)

func TestTwoSum(t *testing.T) {
    cases := []struct {
        name   string
        nums   []int
        target int
        want   []int
    }{
        {"basic", []int{2, 7, 11, 15}, 9, []int{0, 1}},
        {"duplicates", []int{3, 3}, 6, []int{0, 1}},
        {"negative", []int{-3, 4, 8, 2}, 5, []int{2, 0}},
    }
    for _, tc := range cases {
        t.Run(tc.name, func(t *testing.T) {
            got := TwoSum(tc.nums, tc.target)
            require.ElementsMatch(t, tc.want, got)
        })
    }
}
```

## TypeScript

Starter in `solution.ts`:

```ts
export function twoSum(nums: number[], target: number): number[] {
  throw new Error("Not implemented");
}
```

Tests in `solution.test.ts`:

```ts
import { describe, expect, it } from "vitest";
import { twoSum } from "./solution";

describe("twoSum", () => {
  it.each([
    { name: "basic", nums: [2, 7, 11, 15], target: 9, want: [0, 1] },
    { name: "duplicates", nums: [3, 3], target: 6, want: [0, 1] },
    { name: "negative", nums: [-3, 4, 8, 2], target: 5, want: [0, 2] },
  ])("$name", ({ nums, target, want }) => {
    expect(twoSum([...nums], target).sort((a, b) => a - b)).toEqual(want);
  });
});
```

## Python

Starter in `solution.py`:

```python
def two_sum(nums: list[int], target: int) -> list[int]:
    raise NotImplementedError
```

Tests in `test_solution.py`:

```python
import unittest

from solution import two_sum


class TestTwoSum(unittest.TestCase):
    def test_cases(self):
        cases = [
            ("basic", [2, 7, 11, 15], 9, [0, 1]),
            ("duplicates", [3, 3], 6, [0, 1]),
            ("negative", [-3, 4, 8, 2], 5, [0, 2]),
        ]
        for name, nums, target, want in cases:
            with self.subTest(name=name):
                self.assertCountEqual(two_sum(nums, target), want)


if __name__ == "__main__":
    unittest.main()
```
