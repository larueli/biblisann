/** An amount from the API, written as the language writes money. */
export function money(price: { amount: string; currency?: string }, language: string): string {
  return new Intl.NumberFormat(language, {
    style: "currency",
    currency: price.currency ?? "EUR",
  }).format(Number(price.amount));
}
