import { useState } from "react";
import { Person, Task } from "@/types";
import AddPerson from "./AddPerson";
import Avatar, { personColour } from "./Avatar";

export const UNASSIGNED = "unassigned";

interface PeopleProps {
  tasks: Task[];
  people: Person[];
  selected: string | null;
  onSelect: (id: string | null) => void;
  onAdded: (person: Person) => void;
  onRemove: (person: Person) => void;
}

/** Who has what. Choosing someone shows only their tasks. */
export default function People({ tasks, people, selected, onSelect, onAdded, onRemove }: PeopleProps) {
  const [confirming, setConfirming] = useState<string | null>(null);
  const rows = [
    ...people.map((person) => ({ id: person.id, name: person.name, person, tasks: tasks.filter((t) => t.assignee_ids.includes(person.id)) })),
    { id: UNASSIGNED, name: "Unassigned", person: undefined, tasks: tasks.filter((t) => t.assignee_ids.length === 0) },
  ].filter((row) => row.person || row.tasks.length > 0);

  return (
    <section aria-labelledby="people">
      <div className="mb-2 flex h-8 items-center justify-between xl:px-3">
        <h2 id="people" className="font-semibold">
          People
        </h2>
        {selected && (
          <button onClick={() => onSelect(null)} className="button button-small text-tide">
            Show everyone
          </button>
        )}
      </div>
      <ul className="-mx-4 flex gap-1 overflow-x-auto px-4 py-1 md:-mx-8 md:px-8 xl:mx-0 xl:flex-col xl:overflow-visible xl:px-0">
        {rows.map((row) => {
          const open = row.tasks.filter((t) => t.status !== "DONE").length;
          return (
            <li key={row.id} className="w-52 shrink-0 xl:w-auto">
              <button
                aria-pressed={selected === row.id}
                onClick={() => {
                  setConfirming(null);
                  onSelect(selected === row.id ? null : row.id);
                }}
                className={`w-full rounded-2xl p-3 text-left transition-colors duration-200 ${selected === row.id ? "bg-white shadow-card" : "hover:bg-white/60"}`}
              >
                <span className="flex items-center gap-2.5">
                  <Avatar person={row.person} size={28} />
                  <span className="min-w-0 flex-1 truncate text-sm font-medium">{row.name}</span>
                  <span className="text-xs text-soft">{open} open</span>
                </span>
                <Rod tasks={row.tasks} colour={row.person ? personColour(row.person) : "#566079"} />
              </button>
              {selected === row.id && row.person && (
                <button
                  onClick={() => (confirming === row.id ? onRemove(row.person) : setConfirming(row.id))}
                  className="button button-small button-danger mt-1"
                >
                  {confirming === row.id ? "Remove from all their tasks?" : "Remove name"}
                </button>
              )}
            </li>
          );
        })}
        <li className="shrink-0 pt-2 xl:pt-0">
          <AddPerson onAdded={onAdded} />
        </li>
      </ul>
    </section>
  );
}

const BEAD = 13;

/** One abacus rod: a bead per task, which slides to the right when it's done. */
function Rod({ tasks, colour }: { tasks: Task[]; colour: string }) {
  const last = Math.max(12, tasks.length + 1);
  let open = 0;
  let done = 0;

  return (
    <span aria-hidden className="relative mt-3 block" style={{ height: BEAD }}>
      <span className="absolute inset-x-0 top-1/2 h-0.5 -translate-y-1/2 rounded-full bg-ink/15" />
      {tasks.map((task) => {
        const isDone = task.status === "DONE";
        const slot = isDone ? last - done++ : open++;
        return (
          <span
            key={task.id}
            className="absolute top-0 rounded-full ring-1 ring-mist transition-[left,opacity] duration-700 ease-flow"
            style={{
              width: BEAD,
              height: BEAD,
              left: `calc((100% - ${BEAD}px) * ${slot / last})`,
              background: colour,
              opacity: isDone ? 0.35 : 1,
            }}
          />
        );
      })}
    </span>
  );
}
