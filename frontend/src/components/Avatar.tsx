import { User } from "@/types";

const COLOURS = ["#2f62e8", "#0b7c93", "#7c4ddb", "#c2418f", "#a8610c", "#2a7d4f"];

/** The same person always gets the same colour. */
export function personColour(id: string) {
  let hash = 0;
  for (const char of id) hash = (hash * 31 + char.charCodeAt(0)) >>> 0;
  return COLOURS[hash % COLOURS.length];
}

export default function Avatar({ user, size = 24 }: { user?: User; size?: number }) {
  const words = user?.full_name.split(/\s+/) ?? [];
  const initials = [words[0], words.length > 1 ? words[words.length - 1] : ""].map((w) => w?.[0] ?? "").join("");

  return (
    <span
      aria-hidden
      style={{ width: size, height: size, fontSize: size * 0.4, background: user && personColour(user.id) }}
      className={`inline-flex shrink-0 items-center justify-center rounded-full font-semibold uppercase ${user ? "text-white" : "border-2 border-dashed border-soft/50"}`}
    >
      {initials}
    </span>
  );
}
