import { describe, expect, it } from "vitest";

import { calendarDate, dateTime, dateTimeSeconds, fileSize, list, money, number, oneDecimal, preciseMoney, seconds, shortDate, shortDateTime, wallClock, wibDate, wibDateTime } from "@/lib/format";

// Intl puts a no-break space in some formats, and ICU versions disagree on "10.00" or "10:00".
const plain = (text: string) => text.replace(/\s/g, " ").replace(/(\d{2}):(\d{2})/g, "$1.$2");

describe("money", () => {
  it("shows two decimals", () => {
    expect(money(0)).toBe("US$0,00");
    expect(plain(money(10_000))).toBe("US$0,01");
    expect(plain(money(1_742_600))).toBe("US$1,74");
  });

  it("shows an amount under a cent as '< US$0,01', not as zero", () => {
    expect(plain(money(1_400))).toBe("< US$0,01");
    expect(plain(money(9_999))).toBe("< US$0,01");
  });

  it("keeps up to four decimals for the price of one attempt", () => {
    expect(plain(preciseMoney(1_400))).toBe("US$0,0014");
    expect(plain(preciseMoney(100_000))).toBe("US$0,10");
  });
});

describe("numbers", () => {
  it("writes the Indonesian decimal comma and thousands point", () => {
    expect(number(12_345.67)).toBe("12.345,7");
    expect(number(0)).toBe("0");
    expect(oneDecimal(1)).toBe("1,0");
    expect(seconds(1_250)).toBe("1,25");
    expect(seconds(3_000)).toBe("3");
  });

  it("writes a file size in KB below one MB", () => {
    expect(fileSize(1536)).toBe("1,5 KB");
    expect(fileSize(3 * 1024 * 1024)).toBe("3 MB");
  });

  it("joins names as an Indonesian list", () => {
    expect(list(["Instagram", "TikTok"])).toBe("Instagram dan TikTok");
  });
});

describe("dates", () => {
  const local = new Date(2026, 11, 15, 10, 5, 9).toISOString();

  it("writes a moment in the reader's own time zone", () => {
    expect(plain(dateTime(local))).toBe("15 Des 2026, 10.05");
    expect(plain(dateTimeSeconds(local))).toBe("15 Des 2026, 10.05.09");
    expect(plain(shortDateTime(local))).toBe("15 Des, 10.05");
    expect(shortDate(local)).toBe("15 Des 2026");
  });

  it("pins Jakarta time where the screen says WIB", () => {
    expect(plain(wibDateTime("2026-12-15T18:30:00Z"))).toBe("16 Des 2026, 01.30 WIB");
    expect(wibDate("2026-12-15T18:30:00Z")).toBe("16 Des 2026");
  });

  it("never moves a calendar date or a wall-clock time to another zone", () => {
    expect(calendarDate("2027-01-31")).toBe("31 Januari 2027");
    expect(calendarDate("2027-01-31T00:00:00Z")).toBe("31 Januari 2027");
    expect(plain(wallClock("2026-12-15T03:00"))).toBe("15 Des 2026, 03.00");
  });
});
