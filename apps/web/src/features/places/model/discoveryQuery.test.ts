import { describe, expect, it } from "vitest";
import {
  EMPTY_DISCOVERY_QUERY,
  MAX_KEYWORD_LENGTH,
  parseDiscoveryQuery,
  toAddressParams,
  toSearchParams,
  type DiscoveryQuery,
} from "./discoveryQuery";

function parse(search: string) {
  return parseDiscoveryQuery(new URLSearchParams(search));
}

describe("discovery query codec (T04.1-D)", () => {
  it("reads an empty address as the empty query", () => {
    expect(parse("")).toEqual(EMPTY_DISCOVERY_QUERY);
  });

  it("round-trips the keyword, repeated filters, weekday and time", () => {
    const query: DiscoveryQuery = {
      q: "bảo tàng",
      types: ["museum", "market"],
      districts: ["Quận 1", "Củ Chi"],
      priceLevels: [1, 2],
      weekday: "mon",
      time: "10:00",
    };

    const address = toAddressParams(query);

    expect(address.getAll("type")).toEqual(["museum", "market"]);
    expect(address.getAll("district")).toEqual(["Quận 1", "Củ Chi"]);
    expect(address.getAll("priceLevel")).toEqual(["1", "2"]);
    expect(
      parseDiscoveryQuery(new URLSearchParams(address.toString())),
    ).toEqual(query);
  });

  it("preserves Vietnamese diacritics through an encoded address", () => {
    const query = { ...EMPTY_DISCOVERY_QUERY, q: "phở", districts: ["Quận 1"] };

    const text = toAddressParams(query).toString();

    expect(text).toContain("q=ph%E1%BB%9F");
    expect(parse(text)).toEqual(query);
  });

  it("keeps a decoded address's Vietnamese text unchanged", () => {
    expect(parse("q=Bến Thành&district=Củ Chi")).toMatchObject({
      q: "Bến Thành",
      districts: ["Củ Chi"],
    });
  });

  it("writes only the values that are set", () => {
    expect(toAddressParams(EMPTY_DISCOVERY_QUERY).toString()).toBe("");
    expect(
      toAddressParams({ ...EMPTY_DISCOVERY_QUERY, weekday: "sun" }).toString(),
    ).toBe("weekday=sun");
    expect(
      toAddressParams({ ...EMPTY_DISCOVERY_QUERY, time: "20:00" }).toString(),
    ).toBe("time=20%3A00");
  });

  it("drops values outside the allowed weekday, time and price-level ranges", () => {
    expect(
      parse(
        "weekday=funday&time=24:00&priceLevel=0&priceLevel=5&priceLevel=x&priceLevel=2.5&priceLevel=3",
      ),
    ).toEqual({ ...EMPTY_DISCOVERY_QUERY, priceLevels: [3] });
    expect(parse("time=9:00").time).toBeNull();
    expect(parse("time=12:60").time).toBeNull();
    expect(parse("time=23:59").time).toBe("23:59");
    expect(parse("weekday=SUN").weekday).toBeNull();
  });

  it("drops empty and repeated filter values", () => {
    expect(
      parse("type=&type=museum&type=museum&district=&district=Quận 1"),
    ).toMatchObject({ types: ["museum"], districts: ["Quận 1"] });
  });

  it("trims the keyword and caps it at 100 characters", () => {
    expect(parse("q=%20%20phở%20%20").q).toBe("phở");
    expect(parse("q=%20%20%20").q).toBe("");

    const long = "ế".repeat(MAX_KEYWORD_LENGTH + 20);
    expect(Array.from(parse(`q=${encodeURIComponent(long)}`).q)).toHaveLength(
      MAX_KEYWORD_LENGTH,
    );
  });

  it("does not split a surrogate pair when it caps the keyword", () => {
    const text = "😀".repeat(MAX_KEYWORD_LENGTH + 1);

    expect(Array.from(parse(`q=${encodeURIComponent(text)}`).q)).toEqual(
      Array.from("😀".repeat(MAX_KEYWORD_LENGTH)),
    );
  });

  it("ignores parameters that are not part of the discovery address", () => {
    expect(parse("lang=en&limit=5&cursor=abc&utm=1")).toEqual(
      EMPTY_DISCOVERY_QUERY,
    );
  });

  it("builds search parameters in contract order without empty values", () => {
    const params = toSearchParams(
      {
        q: " ben thanh ",
        types: ["museum"],
        districts: ["Quận 1"],
        priceLevels: [1, 2],
        weekday: "mon",
        time: "10:00",
      },
      { lang: "en", limit: 20, cursor: "c1" },
    );

    expect([...params.entries()]).toEqual([
      ["q", "ben thanh"],
      ["type", "museum"],
      ["district", "Quận 1"],
      ["priceLevel", "1"],
      ["priceLevel", "2"],
      ["weekday", "mon"],
      ["time", "10:00"],
      ["lang", "en"],
      ["limit", "20"],
      ["cursor", "c1"],
    ]);
    expect([
      ...toSearchParams(EMPTY_DISCOVERY_QUERY, { lang: "vi" }).keys(),
    ]).toEqual(["lang"]);
  });
});
