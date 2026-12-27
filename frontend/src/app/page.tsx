"use client";

import React, { useEffect, useState } from "react";
import { DndContext, DragEndEvent, useDroppable, useDraggable } from "@dnd-kit/core";
import { Plus } from "lucide-react";
import { Task, TaskStatus } from "@/types";
import CreateTaskModal from "@/components/CreateTaskModal";

const COLUMNS: { id: TaskStatus; label: string }[] = [
  { id: "BACKLOG", label: "Backlog" },
  { id: "TODO", label: "To Do" },
  { id: "IN_PROGRESS", label: "In Progress" },
  { id: "REVIEW", label: "Review" },
  { id: "DONE", label: "Done" },
];

export default function BoardPage() {
  const [tasks, setTasks] = useState<Task[]>([]);
  const [isModalOpen, setIsModalOpen] = useState(false);

  useEffect(() => {
    fetch("http://localhost:8080/tasks")
      .then((res) => res.json())
      .then((data) => setTasks(data))
      .catch((err) => console.error("Error fetching tasks:", err));

    const ws = new WebSocket("ws://localhost:8080/ws");

    ws.onmessage = (event) => {
      const msg = JSON.parse(event.data);

      if (msg.event === "TASK_UPDATED") {
        setTasks((prev) =>
          prev.map((t) => (t.id === msg.data.id ? msg.data : t))
        );
      } else if (msg.event === "TASK_CREATED") {
        // Prepend new task into state across all active screens
        setTasks((prev) => [msg.data, ...prev]);
      }
    };

    return () => ws.close();
  }, []);

  const handleDragEnd = async (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over) return;

    const taskId = active.id as string;
    const newStatus = over.id as TaskStatus;

    const currentTask = tasks.find((t) => t.id === taskId);
    if (!currentTask || currentTask.status === newStatus) return;

    setTasks((prev) =>
      prev.map((t) => (t.id === taskId ? { ...t, status: newStatus } : t))
    );

    try {
      const res = await fetch(`http://localhost:8080/tasks/${taskId}/status`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ status: newStatus }),
      });
      if (!res.ok) throw new Error("Failed status update");
    } catch (err) {
      console.error(err);
      setTasks((prev) =>
        prev.map((t) => (t.id === taskId ? { ...t, status: currentTask.status } : t))
      );
    }
  };

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100 p-8">
      <header className="mb-8 flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">ABACUS Committee Operations</h1>
          <p className="text-sm text-slate-400">Live operational sync engine</p>
        </div>
        <button
          onClick={() => setIsModalOpen(true)}
          className="flex items-center gap-1.5 rounded-md bg-indigo-600 px-3.5 py-2 text-xs font-semibold text-white hover:bg-indigo-500 shadow-md transition-colors"
        >
          <Plus size={16} />
          New Task
        </button>
      </header>

      <CreateTaskModal isOpen={isModalOpen} onClose={() => setIsModalOpen(false)} />

      <DndContext onDragEnd={handleDragEnd}>
        <div className="grid grid-cols-1 md:grid-cols-5 gap-4">
          {COLUMNS.map((col) => (
            <KanbanColumn
              key={col.id}
              column={col}
              tasks={tasks.filter((t) => t.status === col.id)}
            />
          ))}
        </div>
      </DndContext>
    </div>
  );
}

function KanbanColumn({ column, tasks }: { column: { id: TaskStatus; label: string }; tasks: Task[] }) {
  const { setNodeRef } = useDroppable({ id: column.id });

  return (
    <div ref={setNodeRef} className="bg-slate-900 border border-slate-800 rounded-lg p-3 min-h-[550px] flex flex-col">
      <div className="flex items-center justify-between mb-3 px-1">
        <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">{column.label}</h2>
        <span className="text-xs bg-slate-800 text-slate-400 px-2 py-0.5 rounded-full">{tasks.length}</span>
      </div>
      <div className="flex flex-col gap-2 flex-1">
        {tasks.map((task) => (
          <TaskCard key={task.id} task={task} />
        ))}
      </div>
    </div>
  );
}

function TaskCard({ task }: { task: Task }) {
  const { attributes, listeners, setNodeRef, transform } = useDraggable({ id: task.id });

  const style = transform
    ? { transform: `translate3d(${transform.x}px, ${transform.y}px, 0)` }
    : undefined;

  return (
    <div
      ref={setNodeRef}
      style={style}
      {...listeners}
      {...attributes}
      className="p-3 bg-slate-800 border border-slate-700 rounded shadow-sm hover:border-slate-500 cursor-grab active:cursor-grabbing transition-colors"
    >
      <div className="text-sm font-medium text-slate-200">{task.title}</div>
      {task.description && (
        <p className="text-xs text-slate-400 mt-1 line-clamp-2">{task.description}</p>
      )}
      <div className="mt-3 flex items-center justify-between text-xs text-slate-400">
        <span className="font-mono text-[10px] uppercase bg-slate-900 px-1.5 py-0.5 rounded border border-slate-800">
          {task.priority}
        </span>
        <span>v{task.version}</span>
      </div>
    </div>
  );
}