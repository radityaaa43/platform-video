// Every number and date a person reads is written here, the Indonesian way. Form values (datetime-local, YYYY-MM-DD) are not display text.
const usd = new Intl.NumberFormat("id-ID", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 2 });
const preciseUsd = new Intl.NumberFormat("id-ID", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 4 });

/** The cost formatter: micro-USD (1 USD = 1,000,000) as "US$1,74"; a positive amount under a cent reads "< US$0,01". The data keeps its micros. */
export const money = (micros: number) => (micros > 0 && micros < 10_000 ? `< ${usd.format(0.01)}` : usd.format(micros / 1_000_000));

/** The price of one attempt, often under a cent, with up to four decimals: "US$0,0014". */
export const preciseMoney = (micros: number) => preciseUsd.format(micros / 1_000_000);

const upToOne = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 });
const exactlyOne = new Intl.NumberFormat("id-ID", { minimumFractionDigits: 1, maximumFractionDigits: 1 });
const upToThree = new Intl.NumberFormat("id-ID", { maximumFractionDigits: 3 });

/** "12.345,7": at most one decimal. */
export const number = (value: number) => upToOne.format(value);

/** "1,0": always one decimal, for measured values that line up. */
export const oneDecimal = (value: number) => exactlyOne.format(value);

/** Milliseconds as exact seconds, "1,25", without the unit. */
export const seconds = (ms: number) => upToThree.format(ms / 1000);

export const fileSize = (bytes: number) => (bytes < 1024 * 1024 ? `${number(bytes / 1024)} KB` : `${number(bytes / 1024 / 1024)} MB`);

const names = new Intl.ListFormat("id-ID");

/** "A, B, dan C" ("A, B and C"). */
export const list = (items: string[]) => names.format(items);

const dateTimeFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" });
const dateTimeSecondsFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "medium" });
const shortDateTimeFormat = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const shortDateFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium" });
const wibDateTimeFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short", timeZone: "Asia/Jakarta" });
const wibDateFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeZone: "Asia/Jakarta" });
const wallClockFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" });
const calendarDateFormat = new Intl.DateTimeFormat("id-ID", { dateStyle: "long", timeZone: "UTC" });

/** A moment in the reader's own time zone: "15 Des 2026, 10.00". */
export const dateTime = (iso: string) => dateTimeFormat.format(new Date(iso));

/** The same with seconds, for the audit trail. */
export const dateTimeSeconds = (iso: string) => dateTimeSecondsFormat.format(new Date(iso));

/** The same without the year, for queues of recent work: "15 Des, 10.00". */
export const shortDateTime = (iso: string) => shortDateTimeFormat.format(new Date(iso));

/** The day a moment falls on in the reader's own time zone: "15 Des 2026". */
export const shortDate = (iso: string) => shortDateFormat.format(new Date(iso));

/** A moment in Jakarta time: "15 Des 2026, 10.00 WIB". */
export const wibDateTime = (iso: string) => `${wibDateTimeFormat.format(new Date(iso))} WIB`;

/** The Jakarta day a moment falls on. */
export const wibDate = (iso: string) => wibDateFormat.format(new Date(iso));

/** A "2026-12-15T10:00" that already is local time somewhere, written as it stands. */
export const wallClock = (localTime: string) => wallClockFormat.format(new Date(`${localTime}:00Z`));

/** A date without a time, such as the deadline "2027-01-31": "31 Januari 2027". */
export const calendarDate = (date: string) => calendarDateFormat.format(new Date(date));
