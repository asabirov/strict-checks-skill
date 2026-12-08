// Why: the mail server refuses a subject longer than 78 characters.
export const subjectLimit = 78;

/* Why: some mail clients cut the subject at the first line break. */
export function subject(text: string): string {
  // eslint-disable-next-line @typescript-eslint/no-magic-numbers
  return text.slice(0, subjectLimit);
}
