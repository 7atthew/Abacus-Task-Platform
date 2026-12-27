const DAY = 24 * 60 * 60 * 1000;

/** Whole days from today until a YYYY-MM-DD date. Negative means it has passed. */
export function daysUntil(date: string) {
  const now = new Date();
  const [year, month, day] = date.split("-").map(Number);
  return Math.round((Date.UTC(year, month - 1, day) - Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())) / DAY);
}

export function dueLabel(date: string) {
  const days = daysUntil(date);
  if (days < -1) return `${-days} days late`;
  if (days === -1) return "1 day late";
  if (days === 0) return "Today";
  if (days === 1) return "Tomorrow";
  return new Date(`${date}T00:00`).toLocaleDateString("en-GB", {
    weekday: days < 7 ? "short" : undefined,
    day: "numeric",
    month: "short",
  });
}
