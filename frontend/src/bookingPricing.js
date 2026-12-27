export function bookingSlotPrice(court, settings, date, minute) {
  if (!court) return 0
  const day = new Date(date + 'T00:00:00Z').getUTCDay()
  const localDay = (day + Math.floor(minute / 1440)) % 7
  return Number((!settings?.useSamePrice ? court.slotPrices?.[`${localDay}:${minute % 1440}`] : undefined) ?? court.pricePerInterval ?? 0)
}
export function bookingDateTimePrice(court, settings, dateTime) {
  const [date, time] = dateTime.split('T')
  const [hour, minute] = time.split(':').map(Number)
  return bookingSlotPrice(court, settings, date, hour * 60 + minute)
}
