"use client";

import { useRef, useState } from "react";
import Image from "next/image";
import {
  DndContext,
  DragEndEvent,
  DragOverlay,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  useDroppable,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import { Plus } from "lucide-react";
import { Person, STATUSES, Task, TaskStatus } from "@/types";
import { api, ApiError, errorMessage } from "@/lib/api";
import { useBoard } from "@/lib/useBoard";
import { useFlip } from "@/lib/useFlip";
import ComingUp from "./ComingUp";
import People, { UNASSIGNED } from "./People";
import TaskCard, { LiftedCard } from "./TaskCard";
import TaskModal from "./TaskModal";

/** Soonest deadline first, then tasks without one, most recent first. */
function byDeadline(a: Task, b: Task) {
  if (a.due_date !== b.due_date) {
    if (!a.due_date) return 1;
    if (!b.due_date) return -1;
    return a.due_date < b.due_date ? -1 : 1;
  }
  return b.updated_at.localeCompare(a.updated_at);
}

export default function Board() {
  const { tasks, people, loaded, connected, saveTask, removeTask, addPerson } = useBoard();
  const [moving, setMoving] = useState<Record<string, TaskStatus>>({});
  const [modal, setModal] = useState<{ task: Task | null } | null>(null);
  const [error, setError] = useState("");
  const [person, setPerson] = useState<string | null>(null);
  const [dragging, setDragging] = useState<string | null>(null);
  const columns = useRef<HTMLDivElement>(null);
  const dropped = useRef<string | null>(null);
  useFlip(columns, dropped);

  // A small movement or short press starts a drag, so clicks still open the task
  // and phones can still scroll.
  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 200, tolerance: 6 } }),
    useSensor(KeyboardSensor),
  );

  const handleDragEnd = async ({ active, over }: DragEndEvent) => {
    setDragging(null);
    const task = tasks.find((t) => t.id === active.id);
    if (!task || !over || task.id in moving || over.id === task.status) return;
    const status = over.id as TaskStatus;

    dropped.current = task.id;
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

  const removePerson = async (person: Person) => {
    setError("");
    try {
      await api("DELETE", `/people/${person.id}`);
    } catch (err) {
      if (!(err instanceof ApiError && err.status === 404)) setError(`${person.name} wasn't removed. ${errorMessage(err)}`);
    }
  };

  const current = tasks.map((t) => (t.id in moving ? { ...t, status: moving[t.id] } : t)).sort(byDeadline);
  const selected = person === UNASSIGNED || people.some((p) => p.id === person) ? person : null;
  const shown = selected ? current.filter((t) => (selected === UNASSIGNED ? t.assignee_ids.length === 0 : t.assignee_ids.includes(selected))) : current;
  const assigneesOf = (task: Task) => people.filter((p) => task.assignee_ids.includes(p.id));
  const lifted = current.find((t) => t.id === dragging);

  return (
    <main className="relative mx-auto min-h-screen max-w-[110rem] p-4 md:px-8 md:py-6">
      <header className="mb-6 flex items-center gap-3 md:gap-5">
        <Image src="/logo.svg" alt="ABACUS" width={85} height={70} unoptimized priority className="h-14 w-auto md:h-[4.375rem]" />
        <h1 className="mr-auto text-xl font-semibold tracking-tight max-sm:sr-only md:text-2xl">Committee tasks</h1>
        <button onClick={() => setModal({ task: null })} className="button button-primary flex items-center gap-1.5 max-sm:ml-auto">
          <Plus size={16} aria-hidden />
          New task
        </button>
      </header>

      {loaded && !connected && (
        <p role="status" className="mb-4 rounded-2xl bg-amber-100 px-4 py-3 text-sm text-amber-900">
          Connection lost. Reconnecting, so this board may be out of date.
        </p>
      )}
      {error && (
        <p role="alert" className="mb-4 flex justify-between gap-4 rounded-2xl bg-coral/10 px-4 py-3 text-sm text-coral">
          {error}
          <button onClick={() => setError("")} className="font-semibold">
            Dismiss
          </button>
        </p>
      )}

      {loaded ? (
        <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_16rem]">
          <aside className="flex min-w-0 flex-col gap-8 xl:order-last xl:pt-3">
            <ComingUp tasks={shown} onOpen={(task) => setModal({ task })} />
            <People tasks={current} people={people} selected={selected} onSelect={setPerson} onAdded={addPerson} onRemove={removePerson} />
          </aside>
          <DndContext
            id="board"
            sensors={sensors}
            onDragStart={({ active }) => setDragging(String(active.id))}
            onDragCancel={() => setDragging(null)}
            onDragEnd={handleDragEnd}
          >
            {tasks.length === 0 && (
              <div className="pointer-events-none absolute inset-x-0 bottom-[12vh] flex flex-col items-center gap-5 text-center text-soft max-md:hidden">
                <Image src="/cloud.svg" alt="" width={260} height={161} unoptimized className="opacity-10" />
                <p>Nothing to do yet. Add the first task to get started.</p>
              </div>
            )}
            <div ref={columns} className="relative grid grid-cols-1 gap-2 max-md:-mx-2 md:-mx-3 md:grid-cols-5 md:gap-0">
              {STATUSES.map((column) => (
                <Column key={column.id} id={column.id} label={column.label}>
                  {shown
                    .filter((t) => t.status === column.id)
                    .map((task) => (
                      <TaskCard key={task.id} task={task} assignees={assigneesOf(task)} onOpen={() => setModal({ task })} />
                    ))}
                </Column>
              ))}
            </div>
            <DragOverlay dropAnimation={{ duration: 320, easing: "cubic-bezier(0.22, 1, 0.36, 1)" }}>
              {lifted && <LiftedCard task={lifted} assignees={assigneesOf(lifted)} />}
            </DragOverlay>
          </DndContext>
        </div>
      ) : (
        <p className="text-sm text-soft">Loading tasks...</p>
      )}

      {modal && (
        <TaskModal
          task={modal.task}
          people={people}
          onPersonAdded={addPerson}
          onSaved={saveTask}
          onDeleted={removeTask}
          onClose={() => setModal(null)}
        />
      )}
    </main>
  );
}

function Column({ id, label, children }: { id: TaskStatus; label: string; children: React.ReactNode[] }) {
  const { setNodeRef, isOver } = useDroppable({ id });

  return (
    <section
      ref={setNodeRef}
      aria-label={label}
      className={`flex min-w-0 flex-col rounded-3xl p-2 pb-4 transition-colors duration-300 md:min-h-[70vh] md:p-3 ${isOver ? "bg-lane" : ""}`}
    >
      <h2 className="mb-2 flex h-8 items-center gap-2 px-1 font-semibold">
        {label}
        <span className="text-sm font-normal text-soft">{children.length}</span>
      </h2>
      <div className="flex flex-col gap-3">{children}</div>
    </section>
  );
}
