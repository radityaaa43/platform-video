const usd = new Intl.NumberFormat("id-ID", { style: "currency", currency: "USD", minimumFractionDigits: 2, maximumFractionDigits: 4 });

/** Formats micro-USD (1 USD = 1,000,000) for display. */
export const money = (micros: number) => usd.format(micros / 1_000_000);
