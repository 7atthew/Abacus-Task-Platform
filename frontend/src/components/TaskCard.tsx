import { useDraggable } from "@dnd-kit/core";
import { Task, User } from "@/types";
import { daysUntil, dueLabel } from "@/lib/dates";
import Avatar from "./Avatar";

interface TaskCardProps {
  task: Task;
  assignee?: User;
}

const CARD = "rounded-2xl bg-white p-4 shadow-card select-none";

export default function TaskCard({ task, assignee, onOpen }: TaskCardProps & { onOpen: () => void }) {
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
      <CardContent task={task} assignee={assignee} />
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

function CardContent({ task, assignee }: TaskCardProps) {
  const done = task.status === "DONE";
  const late = !done && task.due_date !== null && daysUntil(task.due_date) < 0;

  return (
    <>
      <button className={`block w-full text-left text-[0.9375rem] leading-snug font-semibold break-words ${done ? "text-soft" : ""}`}>
        {task.title}
      </button>
      {task.description && !done && <p className="mt-1 line-clamp-2 text-sm leading-snug break-words text-soft">{task.description}</p>}
      <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1.5 text-xs text-soft">
        <span className="flex min-w-0 items-center gap-1.5">
          <Avatar user={assignee} size={22} />
          <span className="truncate">{assignee?.full_name.split(" ")[0] ?? "Unassigned"}</span>
        </span>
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
