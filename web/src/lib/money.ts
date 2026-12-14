const usd = new Intl.NumberFormat("id-ID", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 2 });

/** The one cost formatter: micro-USD (1 USD = 1,000,000) as "US$1,74"; a positive amount under a cent reads "< US$0,01". The data keeps its micros. */
export const money = (micros: number) => (micros > 0 && micros < 10_000 ? `< ${usd.format(0.01)}` : usd.format(micros / 1_000_000));
