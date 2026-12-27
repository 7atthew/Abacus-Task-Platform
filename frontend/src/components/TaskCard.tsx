import { useDraggable } from "@dnd-kit/core";
import { Person, Task } from "@/types";
import { daysUntil, dueLabel } from "@/lib/dates";
import Avatar from "./Avatar";

interface TaskCardProps {
  task: Task;
  assignees: Person[];
}

const CARD = "rounded-2xl bg-white p-4 shadow-card select-none";

export default function TaskCard({ task, assignees, onOpen }: TaskCardProps & { onOpen: () => void }) {
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({ id: task.id });

  return (
    <div
      ref={setNodeRef}
      data-flip={task.id}
      {...listeners}
      {...attributes}
      onClick={onOpen}
      className={`${CARD} cursor-grab transition-shadow duration-200 hover:shadow-lift ${isDragging ? "opacity-30" : ""}`}
    >
      <CardContent task={task} assignees={assignees} />
    </div>
  );
}

/** The copy that follows the pointer while dragging. */
export function LiftedCard(props: TaskCardProps) {
  return (
    <div className={`${CARD} lifted cursor-grabbing`}>
      <CardContent {...props} />
    </div>
  );
}

function CardContent({ task, assignees }: TaskCardProps) {
  const done = task.status === "DONE";
  const late = !done && task.due_date !== null && daysUntil(task.due_date) < 0;

  return (
    <>
      <button className={`block w-full text-left text-[0.9375rem] leading-snug font-semibold break-words ${done ? "text-soft" : ""}`}>
        {task.title}
      </button>
      {task.description && !done && <p className="mt-1 line-clamp-2 text-sm leading-snug break-words text-soft">{task.description}</p>}
      <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1.5 text-xs text-soft">
        <Assignees people={assignees} />
        {!done && task.due_date && <span className={`ml-auto ${late ? "font-semibold text-coral" : ""}`}>{dueLabel(task.due_date)}</span>}
      </div>
      {!done && (task.priority === "URGENT" || task.priority === "HIGH") && (
        <p className={`mt-3 flex items-center gap-1.5 text-xs font-medium ${task.priority === "URGENT" ? "text-coral" : "text-[#96560a]"}`}>
          <span className="size-1.5 rounded-full bg-current" />
          {task.priority === "URGENT" ? "Urgent" : "High priority"}
        </p>
      )}
    </>
  );
}

/** Initials for everyone on the task, with the name when there is only one. */
function Assignees({ people }: { people: Person[] }) {
  const shown = people.length > 4 ? people.slice(0, 3) : people;
  const label = people.length === 0 ? "Unassigned" : people.length === 1 ? people[0].name : "";

  return (
    <span className="flex min-w-0 items-center gap-1.5" title={people.map((p) => p.name).join(", ") || undefined}>
      <span className="flex shrink-0 -space-x-0.5">
        {people.length === 0 && <Avatar size={22} />}
        {shown.map((person) => (
          <span key={person.id} className="flex rounded-full ring-2 ring-white">
            <Avatar person={person} size={22} />
          </span>
        ))}
      </span>
      {people.length > shown.length && <span aria-hidden>+{people.length - shown.length}</span>}
      {label ? <span className="truncate">{label}</span> : <span className="sr-only">{people.map((p) => p.name).join(", ")}</span>}
    </span>
  );
}
