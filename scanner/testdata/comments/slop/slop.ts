// Count the words in the text.
export function words(text: string): number {
  return text.split(" ").length;
}

/*
 * A name is valid when it is not empty
 * and it has no spaces.
 */
export function validName(name: string): boolean {
  return name !== "" && !name.includes(" ");
}

// See https://github.com/asabirov/strict-checks-skill/issues/56
export const limit = 10;
