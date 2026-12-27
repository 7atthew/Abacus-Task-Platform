import { Task } from "@/types";
import { daysUntil, dueLabel } from "@/lib/dates";

/** The next few deadlines. Expects tasks sorted by due date. */
export default function ComingUp({ tasks, onOpen }: { tasks: Task[]; onOpen: (task: Task) => void }) {
  const next = tasks.filter((t) => t.due_date && t.status !== "DONE").slice(0, 5);
  if (next.length === 0) return null;

  return (
    <section aria-labelledby="coming-up" className="hidden xl:block">
      <h2 id="coming-up" className="mb-2 flex h-8 items-center px-3 font-semibold">
        Coming up
      </h2>
      <ul>
        {next.map((task) => (
          <li key={task.id}>
            <button onClick={() => onOpen(task)} className="flex w-full gap-3 rounded-xl px-3 py-2 text-left text-sm transition-colors hover:bg-white/60">
              <span className={`w-20 shrink-0 font-medium ${daysUntil(task.due_date!) < 0 ? "text-coral" : "text-soft"}`}>{dueLabel(task.due_date!)}</span>
              <span className="min-w-0 truncate">{task.title}</span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
