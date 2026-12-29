import { floorToTenth, percentText } from "./percent";

describe("floorToTenth", () => {
  it("rounds down, so 79.96 never reads 80", () => {
    expect(floorToTenth(79.96)).toBe(79.9);
  });

  it("keeps what already has one decimal", () => {
    expect(floorToTenth(82.5)).toBe(82.5);
    expect(floorToTenth(0.7)).toBe(0.7);
    expect(floorToTenth(4.1)).toBe(4.1);
  });

  it("keeps whole numbers and the ends of the scale", () => {
    expect(floorToTenth(0)).toBe(0);
    expect(floorToTenth(100)).toBe(100);
    expect(floorToTenth(80)).toBe(80);
  });

  it("does not lose a tenth to the representation of the number", () => {
    expect(floorToTenth(0.1 + 0.2)).toBe(0.3);
    expect(floorToTenth(57.1)).toBe(57.1);
  });
});

describe("percentText", () => {
  it("always shows one decimal, rounded down", () => {
    expect(percentText(79.96)).toBe("79.9");
    expect(percentText(80)).toBe("80.0");
    expect(percentText(99.99)).toBe("99.9");
  });
});
