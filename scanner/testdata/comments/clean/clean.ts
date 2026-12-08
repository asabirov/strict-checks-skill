// Copyright 2026 Example Authors
// SPDX-License-Identifier: Apache-2.0
// Licensed under the Apache License, Version 2.0.

// Why: the mail server refuses a subject longer than 78 characters.
export const subjectLimit = 78;

/* Why: some mail clients cut the subject at the first line break. */
export function subject(text: string): string {
  // eslint-disable-next-line @typescript-eslint/no-magic-numbers
  // @ts-ignore
  return text.slice(0, subjectLimit);
}
