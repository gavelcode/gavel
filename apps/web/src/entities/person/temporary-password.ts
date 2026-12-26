const ALPHABET = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghkmnopqrstuvwxyz23456789";
const GROUPS = 4;
const GROUP_LENGTH = 5;

export function generateTemporaryPassword(): string {
  const draws = new Uint32Array(GROUPS * GROUP_LENGTH);
  crypto.getRandomValues(draws);
  const characters = Array.from(draws, (draw) => ALPHABET[draw % ALPHABET.length]);
  const groups: string[] = [];
  for (let start = 0; start < characters.length; start += GROUP_LENGTH) {
    groups.push(characters.slice(start, start + GROUP_LENGTH).join(""));
  }
  return groups.join("-");
}
