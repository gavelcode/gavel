import { generateTemporaryPassword } from "./temporary-password";

describe("generateTemporaryPassword", () => {
  it("is long enough for the server and made only of characters that are easy to read out", () => {
    const password = generateTemporaryPassword();

    expect(password.length).toBeGreaterThanOrEqual(16);
    expect(password).toMatch(/^[A-HJ-NP-Za-km-z2-9-]+$/);
  });

  it("draws from the secure random source of the browser, not Math.random", () => {
    const random = vi.spyOn(crypto, "getRandomValues");
    const unsafe = vi.spyOn(Math, "random");

    generateTemporaryPassword();

    expect(random).toHaveBeenCalled();
    expect(unsafe).not.toHaveBeenCalled();
    random.mockRestore();
    unsafe.mockRestore();
  });

  it("gives another one each time", () => {
    const seen = new Set(Array.from({ length: 20 }, () => generateTemporaryPassword()));

    expect(seen.size).toBe(20);
  });
});
