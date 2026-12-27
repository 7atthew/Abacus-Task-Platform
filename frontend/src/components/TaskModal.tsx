"use client";

import { useState } from "react";
import { Person, PRIORITIES, STATUSES, Task, TaskDraft, TaskPriority, TaskStatus } from "@/types";
import { api, ApiError, errorMessage } from "@/lib/api";
import { Field, FormError } from "./Field";
import Modal from "./Modal";
import PersonPicker from "./PersonPicker";

interface TaskModalProps {
  task: Task | null; // null when creating
  people: Person[];
  onPersonAdded: (person: Person) => void;
  onSaved: (task: Task) => void;
  onDeleted: (id: string) => void;
  onClose: () => void;
}

const EMPTY: TaskDraft = {
  title: "",
  description: "",
  status: "BACKLOG",
  priority: "MEDIUM",
  assignee_ids: [],
  due_date: null,
};

export default function TaskModal({ task, people, onPersonAdded, onSaved, onDeleted, onClose }: TaskModalProps) {
  const [draft, setDraft] = useState<TaskDraft>(task ?? EMPTY);
  // Kept from when the form opened, so the server can spot a clash with
  // someone else's edit.
  const [version, setVersion] = useState(task?.version);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);

  const set = (changes: Partial<TaskDraft>) => setDraft((prev) => ({ ...prev, ...changes }));

  const toggleAssignee = (id: string) =>
    setDraft((prev) => ({
      ...prev,
      assignee_ids: prev.assignee_ids.includes(id) ? prev.assignee_ids.filter((a) => a !== id) : [...prev.assignee_ids, id],
    }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    // Leave out anyone who was removed while the form was open.
    const body = { ...draft, assignee_ids: draft.assignee_ids.filter((id) => people.some((p) => p.id === id)) };
    try {
      onSaved(
        task
          ? await api<Task>("PUT", `/tasks/${task.id}`, { ...body, version })
          : await api<Task>("POST", "/tasks", body),
      );
      onClose();
    } catch (err) {
      if (err instanceof ApiError && err.current) {
        onSaved(err.current);
        setDraft(err.current);
        setVersion(err.current.version);
        setError("Someone else changed this task while you were editing. Their version is shown now, so please make your changes again.");
      } else {
        setError(errorMessage(err));
      }
      setBusy(false);
    }
  };

  const remove = async () => {
    if (!task) return;
    setBusy(true);
    setError("");
    try {
      await api("DELETE", `/tasks/${task.id}`);
    } catch (err) {
      if (!(err instanceof ApiError && err.status === 404)) {
        setError(errorMessage(err));
        setBusy(false);
        return;
      }
    }
    onDeleted(task.id);
    onClose();
  };

  return (
    <Modal title={task ? "Edit task" : "New task"} onClose={onClose}>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <Field label="Title">
          <input
            required
            maxLength={255}
            placeholder="e.g. Finalise sponsorship proposal"
            value={draft.title}
            onChange={(e) => set({ title: e.target.value })}
            className="field"
          />
        </Field>
        <Field label="Description">
          <textarea
            rows={4}
            maxLength={5000}
            placeholder="Links, requirements or context"
            value={draft.description}
            onChange={(e) => set({ description: e.target.value })}
            className="field resize-y"
          />
        </Field>
        <PersonPicker people={people} value={draft.assignee_ids} onToggle={toggleAssignee} onAdded={onPersonAdded} />
        <div className="grid grid-cols-2 gap-4 sm:grid-cols-3">
          <Field label="Due date" className="col-span-2 sm:col-span-1">
            <input type="date" value={draft.due_date ?? ""} onChange={(e) => set({ due_date: e.target.value || null })} className="field" />
          </Field>
          <Field label="Status">
            <select value={draft.status} onChange={(e) => set({ status: e.target.value as TaskStatus })} className="field">
              {STATUSES.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.label}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Priority">
            <select value={draft.priority} onChange={(e) => set({ priority: e.target.value as TaskPriority })} className="field">
              {PRIORITIES.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label}
                </option>
              ))}
            </select>
          </Field>
        </div>
        <FormError message={error} />
        <div className="flex items-center gap-2">
          {task && (
            <button type="button" disabled={busy} onClick={() => (confirming ? remove() : setConfirming(true))} className="button button-danger">
              {confirming ? "Delete for good?" : "Delete"}
            </button>
          )}
          <button type="button" onClick={onClose} className="button ml-auto">
            Cancel
          </button>
          <button disabled={busy} className="button button-primary">
            {busy ? "Saving..." : task ? "Save changes" : "Create task"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
