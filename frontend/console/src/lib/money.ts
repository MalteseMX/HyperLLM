export function formatDecimalAmount(value: string, currency: string): string {
  const match = /^(-?)(\d+)(?:\.(\d+))?$/.exec(value)
  if (!match) return `${value} ${currency}`
  const integer = match[2].replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  const fraction = (match[3] ?? '').replace(/0+$/, '').padEnd(2, '0')
  return `${match[1]}${integer}.${fraction} ${currency}`
}
