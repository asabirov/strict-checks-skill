export function parseRuns(value: string | undefined): number {
  const runs = Number(value ?? "3");
  if (!Number.isInteger(runs) || runs <= 0) {
    throw new Error("BENCH_RUNS must be a positive integer");
  }
  return runs;
}

export function missingResults(
  head: Map<string, number>,
  base: Map<string, number>,
): string[] {
  const missing: string[] = [];
  if (head.size === 0) missing.push("the head benchmark gave no result");
  if (base.size === 0) missing.push("the merge-base benchmark gave no result");
  return missing;
}
