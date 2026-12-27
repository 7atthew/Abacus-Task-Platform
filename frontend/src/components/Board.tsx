"use client";

import { useState } from "react";
import {
  DndContext,
  DragEndEvent,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  useDraggable,
  useDroppable,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import { Plus } from "lucide-react";
import { PRIORITIES, STATUSES, Task, TaskStatus, User } from "@/types";
import { api, ApiError, errorMessage } from "@/lib/api";
import { useBoard } from "@/lib/useBoard";
import MembersModal from "./MembersModal";
import PasswordModal from "./PasswordModal";
import TaskModal from "./TaskModal";

interface BoardProps {
  user: User;
  onSignedOut: () => void;
}

type OpenModal = { type: "task"; task: Task | null } | { type: "members" } | { type: "password" } | null;

/** Soonest deadline first, then tasks without one, most recent first. */
function byDeadline(a: Task, b: Task) {
  if (a.due_date !== b.due_date) {
    if (!a.due_date) return 1;
    if (!b.due_date) return -1;
    return a.due_date < b.due_date ? -1 : 1;
  }
  return b.updated_at.localeCompare(a.updated_at);
}

export default function Board({ user, onSignedOut }: BoardProps) {
  const { tasks, users, loaded, connected, saveTask, removeTask } = useBoard(onSignedOut);
  const [moving, setMoving] = useState<Record<string, TaskStatus>>({});
  const [modal, setModal] = useState<OpenModal>(null);
  const [error, setError] = useState("");

  // A small movement or short press starts a drag, so clicks still open the task
  // and phones can still scroll.
  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 200, tolerance: 6 } }),
    useSensor(KeyboardSensor),
  );

  const handleDragEnd = async ({ active, over }: DragEndEvent) => {
    const task = tasks.find((t) => t.id === active.id);
    if (!task || !over || task.id in moving || over.id === task.status) return;
    const status = over.id as TaskStatus;

    setError("");
    setMoving((prev) => ({ ...prev, [task.id]: status }));
    try {
      saveTask(await api<Task>("PUT", `/tasks/${task.id}`, { ...task, status }));
    } catch (err) {
      if (err instanceof ApiError && err.current) saveTask(err.current);
      if (err instanceof ApiError && err.status === 404) removeTask(task.id);
      setError(`"${task.title}" wasn't moved. ${errorMessage(err)}`);
    } finally {
      setMoving((prev) => {
        const rest = { ...prev };
        delete rest[task.id];
        return rest;
      });
    }
  };

  const logOut = async () => {
    try {
      await api("POST", "/logout");
      onSignedOut();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onSignedOut();
      else setError(errorMessage(err));
    }
  };

  const shown = tasks.map((t) => (t.id in moving ? { ...t, status: moving[t.id] } : t)).sort(byDeadline);

  return (
    <main className="min-h-screen p-4 md:p-8">
      <header className="mb-6 flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">ABACUS Committee Tasks</h1>
          <p className="text-sm text-slate-400">Logged in as {user.full_name}</p>
        </div>
        <div className="flex flex-wrap items-center gap-1">
          {user.role === "EXEC" && (
            <button onClick={() => setModal({ type: "members" })} className="button">
              Members
            </button>
          )}
          <button onClick={() => setModal({ type: "password" })} className="button">
            Password
          </button>
          <button onClick={logOut} className="button">
            Log out
          </button>
          <button onClick={() => setModal({ type: "task", task: null })} className="button button-primary flex items-center gap-1.5">
            <Plus size={16} />
            New task
          </button>
        </div>
      </header>

      {loaded && !connected && (
        <p role="status" className="mb-4 rounded-md border border-amber-900 bg-amber-950 px-3 py-2 text-sm text-amber-300">
          Connection lost. Reconnecting, so this board may be out of date.
        </p>
      )}
      {error && (
        <p role="alert" className="mb-4 flex justify-between gap-4 rounded-md border border-red-900 bg-red-950 px-3 py-2 text-sm text-red-300">
          {error}
          <button onClick={() => setError("")} className="font-semibold">
            Dismiss
          </button>
        </p>
      )}

      {loaded ? (
        <DndContext id="board" sensors={sensors} onDragEnd={handleDragEnd}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-5">
            {STATUSES.map((column) => (
              <Column key={column.id} id={column.id} label={column.label}>
                {shown
                  .filter((t) => t.status === column.id)
                  .map((task) => (
                    <TaskCard
                      key={task.id}
                      task={task}
                      assignee={users.find((u) => u.id === task.assignee_id)}
                      onOpen={() => setModal({ type: "task", task })}
                    />
                  ))}
              </Column>
            ))}
          </div>
        </DndContext>
      ) : (
        <p className="text-sm text-slate-400">Loading tasks...</p>
      )}

      {modal?.type === "task" && (
        <TaskModal
          task={modal.task}
          users={users}
          canDelete={user.role !== "OFFICER"}
          onSaved={saveTask}
          onDeleted={removeTask}
          onClose={() => setModal(null)}
        />
      )}
      {modal?.type === "members" && <MembersModal users={users} currentUser={user} onClose={() => setModal(null)} />}
      {modal?.type === "password" && <PasswordModal onClose={() => setModal(null)} />}
    </main>
  );
}

function Column({ id, label, children }: { id: TaskStatus; label: string; children: React.ReactNode[] }) {
  const { setNodeRef, isOver } = useDroppable({ id });

  return (
    <section
      ref={setNodeRef}
      aria-label={label}
      className={`flex min-h-28 min-w-0 flex-col rounded-lg border bg-slate-900 p-3 md:min-h-[550px] ${isOver ? "border-indigo-500" : "border-slate-800"}`}
    >
      <div className="mb-3 flex items-center justify-between px-1">
        <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">{label}</h2>
        <span className="rounded-full bg-slate-800 px-2 py-0.5 text-xs text-slate-400">{children.length}</span>
      </div>
      <div className="flex flex-col gap-2">{children}</div>
    </section>
  );
}

function TaskCard({ task, assignee, onOpen }: { task: Task; assignee?: User; onOpen: () => void }) {
  const { attributes, listeners, setNodeRef, transform, isDragging } = useDraggable({ id: task.id });

  return (
    <div
      ref={setNodeRef}
      style={transform ? { transform: `translate3d(${transform.x}px, ${transform.y}px, 0)` } : undefined}
      {...listeners}
      {...attributes}
      onClick={onOpen}
      className={`cursor-grab rounded border border-slate-700 bg-slate-800 p-3 shadow-sm hover:border-slate-500 active:cursor-grabbing ${isDragging ? "relative z-10 opacity-90" : ""}`}
    >
      <button className="block w-full text-left text-sm font-medium break-words text-slate-200">{task.title}</button>
      {task.description && <p className="mt-1 line-clamp-2 text-xs break-words text-slate-400">{task.description}</p>}
      <div className="mt-3 flex flex-wrap items-center gap-2 text-xs text-slate-400">
        <span className="rounded border border-slate-700 bg-slate-900 px-1.5 py-0.5">
          {PRIORITIES.find((p) => p.id === task.priority)?.label}
        </span>
        {task.due_date && <DueDate date={task.due_date} done={task.status === "DONE"} />}
        <span className="ml-auto truncate">{assignee?.full_name ?? "Unassigned"}</span>
      </div>
    </div>
  );
}

function DueDate({ date, done }: { date: string; done: boolean }) {
  const now = new Date();
  const today = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, "0")).join("-");
  const overdue = !done && date < today;
  const label = new Date(`${date}T00:00`).toLocaleDateString("en-GB", { day: "numeric", month: "short" });

  return <span className={overdue ? "font-semibold text-red-400" : ""}>{overdue ? `Overdue: ${label}` : `Due ${label}`}</span>;
}
