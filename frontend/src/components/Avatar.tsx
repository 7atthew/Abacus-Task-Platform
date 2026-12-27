import { Person } from "@/types";

const COLOURS = ["#2f62e8", "#c2418f", "#0b7c93", "#a8610c", "#7c4ddb", "#2a7d4f", "#b83f3f", "#4a5d8f"];

export function personColour(person: Person) {
  return COLOURS[person.colour % COLOURS.length];
}

export default function Avatar({ person, size = 24 }: { person?: Person; size?: number }) {
  const words = person?.name.split(/\s+/) ?? [];
  const initials = [words[0], words.length > 1 ? words[words.length - 1] : ""].map((w) => w?.[0] ?? "").join("");

  return (
    <span
      aria-hidden
      style={{ width: size, height: size, fontSize: size * 0.4, background: person && personColour(person) }}
      className={`inline-flex shrink-0 items-center justify-center rounded-full font-semibold uppercase ${person ? "text-white" : "border-2 border-dashed border-soft/50"}`}
    >
      {initials}
    </span>
  );
}
